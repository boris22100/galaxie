use serde::Serialize;

#[derive(Serialize)]
pub struct AudioEndpointInfo {
    pub id: String,
    pub name: String,
    pub is_default: bool,
}

#[derive(Serialize)]
pub struct ExclusiveProbeResult {
    pub exclusive_supported: bool,
    pub fallback_to_shared: bool,
    pub detail: String,
}

#[cfg(windows)]
mod imp {
    use super::{AudioEndpointInfo, ExclusiveProbeResult};
    use std::io::Cursor;
    use std::mem;
    use std::sync::atomic::{AtomicBool, Ordering};
    use std::sync::{Arc, Mutex, OnceLock};
    use std::thread;
    use std::time::Duration;
    use symphonia::core::audio::{AudioBufferRef, Signal};
    use symphonia::core::codecs::DecoderOptions;
    use symphonia::core::errors::Error as SymphoniaError;
    use symphonia::core::formats::FormatOptions;
    use symphonia::core::io::MediaSourceStream;
    use symphonia::core::meta::MetadataOptions;
    use symphonia::core::probe::Hint;
    use windows::core::{PCWSTR, PWSTR};
    use windows::Win32::Devices::FunctionDiscovery::PKEY_Device_FriendlyName;
    use windows::Win32::Foundation::S_OK;
    use windows::Win32::Media::Audio::{
        eConsole, eRender, IAudioClient, IAudioRenderClient, IMMDevice, IMMDeviceCollection,
        IMMDeviceEnumerator, MMDeviceEnumerator, AUDCLNT_SHAREMODE_EXCLUSIVE, DEVICE_STATE_ACTIVE,
        WAVEFORMATEX, WAVE_FORMAT_PCM,
    };
    use windows::Win32::System::Com::{
        CoCreateInstance, CoInitializeEx, CoTaskMemFree, CoUninitialize, CLSCTX_ALL,
        COINIT_MULTITHREADED, STGM_READ,
    };

    struct PlaybackControl {
        stop: Arc<AtomicBool>,
        paused: Arc<AtomicBool>,
        /// Positionné par le thread audio en cas d'erreur matérielle
        /// (périphérique débranché, veille, changement de config audio).
        dead: Arc<AtomicBool>,
    }

    static ACTIVE_PLAYBACK: OnceLock<Mutex<Option<PlaybackControl>>> = OnceLock::new();

    fn active_slot() -> &'static Mutex<Option<PlaybackControl>> {
        ACTIVE_PLAYBACK.get_or_init(|| Mutex::new(None))
    }

    /// Dernière lecture réussie (url, cookie, device) pour pouvoir relancer
    /// automatiquement après une perte de périphérique / une veille.
    static LAST_PLAYBACK: OnceLock<Mutex<Option<(String, Option<String>, Option<String>)>>> =
        OnceLock::new();

    fn last_playback() -> &'static Mutex<Option<(String, Option<String>, Option<String>)>> {
        LAST_PLAYBACK.get_or_init(|| Mutex::new(None))
    }

    struct ComGuard {
        initialized: bool,
    }

    impl ComGuard {
        fn new() -> Self {
            let hr = unsafe { CoInitializeEx(None, COINIT_MULTITHREADED) };
            Self {
                initialized: hr.is_ok(),
            }
        }
    }

    impl Drop for ComGuard {
        fn drop(&mut self) {
            if self.initialized {
                unsafe { CoUninitialize() };
            }
        }
    }

    unsafe fn read_friendly_name(device: &IMMDevice) -> String {
        let Ok(store) = device.OpenPropertyStore(STGM_READ) else {
            return "Périphérique audio Windows".to_string();
        };
        let Ok(prop) = store.GetValue(&PKEY_Device_FriendlyName) else {
            return "Périphérique audio Windows".to_string();
        };
        let name = prop.to_string();
        if name.is_empty() {
            "Périphérique audio Windows".to_string()
        } else {
            name
        }
    }

    unsafe fn read_device_id(device: &IMMDevice) -> String {
        let Ok(id_ptr): Result<PWSTR, _> = device.GetId() else {
            return String::new();
        };
        let id = id_ptr.to_string().unwrap_or_default();
        CoTaskMemFree(Some(id_ptr.0 as *const _));
        id
    }

    unsafe fn resolve_device(
        enumerator: &IMMDeviceEnumerator,
        device_id: Option<&str>,
    ) -> Result<IMMDevice, String> {
        match device_id.map(str::trim).filter(|s| !s.is_empty()) {
            Some(id) => {
                let wide: Vec<u16> = id.encode_utf16().chain(std::iter::once(0)).collect();
                enumerator
                    .GetDevice(PCWSTR(wide.as_ptr()))
                    .map_err(|e| format!("GetDevice: {e}"))
            }
            None => enumerator
                .GetDefaultAudioEndpoint(eRender, eConsole)
                .map_err(|e| format!("GetDefaultAudioEndpoint: {e}")),
        }
    }

    fn build_pcm_format(sample_rate: u32, channels: u16, bits_per_sample: u16) -> WAVEFORMATEX {
        let block_align = channels * (bits_per_sample / 8);
        let avg_bytes_per_sec = sample_rate * u32::from(block_align);
        let mut fmt: WAVEFORMATEX = unsafe { mem::zeroed() };
        fmt.wFormatTag = WAVE_FORMAT_PCM as u16;
        fmt.nChannels = channels;
        fmt.nSamplesPerSec = sample_rate;
        fmt.nAvgBytesPerSec = avg_bytes_per_sec;
        fmt.nBlockAlign = block_align;
        fmt.wBitsPerSample = bits_per_sample;
        fmt.cbSize = 0;
        fmt
    }

    pub fn list_endpoints() -> Result<Vec<AudioEndpointInfo>, String> {
        let _com = ComGuard::new();
        unsafe {
            let enumerator: IMMDeviceEnumerator =
                CoCreateInstance(&MMDeviceEnumerator, None, CLSCTX_ALL)
                    .map_err(|e| format!("IMMDeviceEnumerator: {e}"))?;

            let default_id = enumerator
                .GetDefaultAudioEndpoint(eRender, eConsole)
                .ok()
                .map(|d| read_device_id(&d))
                .unwrap_or_default();

            let collection: IMMDeviceCollection = enumerator
                .EnumAudioEndpoints(eRender, DEVICE_STATE_ACTIVE)
                .map_err(|e| format!("EnumAudioEndpoints: {e}"))?;

            let count = collection
                .GetCount()
                .map_err(|e| format!("GetCount: {e}"))?;

            let mut out = Vec::with_capacity(count as usize);
            for i in 0..count {
                let device = collection.Item(i).map_err(|e| format!("Item({i}): {e}"))?;
                let id = read_device_id(&device);
                let name = read_friendly_name(&device);
                out.push(AudioEndpointInfo {
                    is_default: !default_id.is_empty() && id == default_id,
                    id,
                    name,
                });
            }
            Ok(out)
        }
    }

    pub fn probe_exclusive(
        device_id: Option<String>,
        sample_rate: u32,
        channels: u16,
        bits_per_sample: u16,
    ) -> Result<ExclusiveProbeResult, String> {
        let _com = ComGuard::new();
        unsafe {
            let enumerator: IMMDeviceEnumerator =
                CoCreateInstance(&MMDeviceEnumerator, None, CLSCTX_ALL)
                    .map_err(|e| format!("IMMDeviceEnumerator: {e}"))?;
            let device = resolve_device(&enumerator, device_id.as_deref())?;
            let client: IAudioClient = device
                .Activate(CLSCTX_ALL, None)
                .map_err(|e| format!("Activate(IAudioClient): {e}"))?;

            let fmt = build_pcm_format(sample_rate, channels, bits_per_sample);
            let hr = client.IsFormatSupported(AUDCLNT_SHAREMODE_EXCLUSIVE, &fmt, None);
            if hr == S_OK {
                Ok(ExclusiveProbeResult {
                    exclusive_supported: true,
                    fallback_to_shared: false,
                    detail: format!(
                        "WASAPI Exclusif accepté ({sample_rate} Hz / {bits_per_sample} bit / {channels} ch)"
                    ),
                })
            } else {
                Ok(ExclusiveProbeResult {
                    exclusive_supported: false,
                    fallback_to_shared: true,
                    detail: format!(
                        "Mode exclusif refusé ({hr:?}), repli automatique en mode partagé"
                    ),
                })
            }
        }
    }

    pub fn stop_playback() {
        if let Ok(mut guard) = active_slot().lock() {
            if let Some(ctrl) = guard.take() {
                ctrl.stop.store(true, Ordering::SeqCst);
            }
        }
    }

    pub fn set_paused(paused: bool) {
        let mut need_retry = false;
        if let Ok(guard) = active_slot().lock() {
            if let Some(ctrl) = guard.as_ref() {
                ctrl.paused.store(paused, Ordering::SeqCst);
                // Reprise demandée mais le thread audio est mort (veille,
                // périphérique débranché...) → relancer la dernière lecture.
                if !paused && ctrl.dead.load(Ordering::SeqCst) {
                    need_retry = true;
                }
            }
        }
        if need_retry {
            if let Ok(guard) = last_playback().lock() {
                if let Some((url, cookie, device)) = guard.clone() {
                    let _ = play_url(url, cookie, device);
                }
            }
        }
    }

    /// Relance manuelle de la dernière lecture WASAPI Exclusif.
    pub fn retry_last() -> Result<String, String> {
        let item = last_playback()
            .lock()
            .ok()
            .and_then(|g| g.clone());
        match item {
            Some((url, cookie, device)) => play_url(url, cookie, device),
            None => Err("Aucune lecture WASAPI précédente".to_string()),
        }
    }

    fn decode_to_interleaved_i16(buf: AudioBufferRef<'_>, channels: usize) -> Vec<i16> {
        let frames = buf.frames();
        let mut out = Vec::with_capacity(frames * channels);
        match buf {
            AudioBufferRef::S16(b) => {
                for f in 0..frames {
                    for c in 0..channels {
                        out.push(b.chan(c)[f]);
                    }
                }
            }
            AudioBufferRef::S24(b) => {
                for f in 0..frames {
                    for c in 0..channels {
                        out.push((b.chan(c)[f].inner() >> 8) as i16);
                    }
                }
            }
            AudioBufferRef::S32(b) => {
                for f in 0..frames {
                    for c in 0..channels {
                        out.push((b.chan(c)[f] >> 16) as i16);
                    }
                }
            }
            AudioBufferRef::F32(b) => {
                for f in 0..frames {
                    for c in 0..channels {
                        let s = b.chan(c)[f].clamp(-1.0, 1.0);
                        out.push((s * 32767.0) as i16);
                    }
                }
            }
            AudioBufferRef::F64(b) => {
                for f in 0..frames {
                    for c in 0..channels {
                        let s = b.chan(c)[f].clamp(-1.0, 1.0);
                        out.push((s * 32767.0) as i16);
                    }
                }
            }
            AudioBufferRef::U8(b) => {
                for f in 0..frames {
                    for c in 0..channels {
                        out.push(((b.chan(c)[f] as i16) - 128) << 8);
                    }
                }
            }
            _ => {}
        }
        out
    }

    pub fn play_url(url: String, cookie: Option<String>, device_id: Option<String>) -> Result<String, String> {
        stop_playback();

        if let Ok(mut last) = last_playback().lock() {
            *last = Some((url.clone(), cookie.clone(), device_id.clone()));
        }

        // 1. Télécharger le flux audio
        let http = reqwest::blocking::Client::new();
        let mut req = http.get(&url);
        if let Some(c) = cookie.as_deref().filter(|s| !s.is_empty()) {
            req = req.header("Cookie", c);
        }
        let bytes = req
            .send()
            .map_err(|e| format!("HTTP: {e}"))?
            .error_for_status()
            .map_err(|e| format!("HTTP status: {e}"))?
            .bytes()
            .map_err(|e| format!("Body: {e}"))?;

        // 2. Sonder le format avec Symphonia
        let mss = MediaSourceStream::new(Box::new(Cursor::new(bytes.to_vec())), Default::default());
        let probed = symphonia::default::get_probe()
            .format(&Hint::new(), mss, &FormatOptions::default(), &MetadataOptions::default())
            .map_err(|e| format!("Probe audio: {e}"))?;

        let track = probed
            .format
            .default_track()
            .ok_or_else(|| "Aucune piste audio trouvée".to_string())?;
        let track_id = track.id;
        let sample_rate = track.codec_params.sample_rate.unwrap_or(44100);
        let channels = track.codec_params.channels.map(|c| c.count() as u16).unwrap_or(2);
        let codec_params = track.codec_params.clone();

        // 3. Vérifier l'ouverture WASAPI Exclusif avant de lancer le thread
        let probe = probe_exclusive(device_id.clone(), sample_rate, channels, 16)?;
        if !probe.exclusive_supported {
            return Err(probe.detail);
        }

        let stop = Arc::new(AtomicBool::new(false));
        let paused = Arc::new(AtomicBool::new(false));
        let dead = Arc::new(AtomicBool::new(false));
        if let Ok(mut guard) = active_slot().lock() {
            *guard = Some(PlaybackControl {
                stop: stop.clone(),
                paused: paused.clone(),
                dead: dead.clone(),
            });
        }

        let info = format!("WASAPI Exclusif actif ({sample_rate} Hz / 16 bit / {channels} ch)");
        let mut format = probed.format;

        thread::spawn(move || {
            let _com = ComGuard::new();
            let Ok(mut decoder) = symphonia::default::get_codecs().make(&codec_params, &DecoderOptions::default()) else {
                dead.store(true, Ordering::SeqCst);
                return;
            };

            unsafe {
                let Ok(enumerator): Result<IMMDeviceEnumerator, _> =
                    CoCreateInstance(&MMDeviceEnumerator, None, CLSCTX_ALL)
                else {
                    dead.store(true, Ordering::SeqCst);
                    return;
                };
                let Ok(device) = resolve_device(&enumerator, device_id.as_deref()) else {
                    dead.store(true, Ordering::SeqCst);
                    return;
                };
                let Ok(client): Result<IAudioClient, _> = device.Activate(CLSCTX_ALL, None) else {
                    dead.store(true, Ordering::SeqCst);
                    return;
                };

                let mut default_period = 0i64;
                let mut min_period = 0i64;
                let _ = client.GetDevicePeriod(Some(&mut default_period), Some(&mut min_period));
                let buf_duration = (default_period.max(100_000)) * 4;
                let fmt = build_pcm_format(sample_rate, channels, 16);

                if client
                    .Initialize(AUDCLNT_SHAREMODE_EXCLUSIVE, 0, buf_duration, 0, &fmt, None)
                    .is_err()
                {
                    dead.store(true, Ordering::SeqCst);
                    return;
                }
                let Ok(buffer_frames) = client.GetBufferSize() else {
                    dead.store(true, Ordering::SeqCst);
                    return;
                };
                let Ok(render_client) = client.GetService::<IAudioRenderClient>() else {
                    dead.store(true, Ordering::SeqCst);
                    return;
                };
                if client.Start().is_err() {
                    dead.store(true, Ordering::SeqCst);
                    return;
                }

                let ch_usize = usize::from(channels);
                let mut pending: Vec<i16> = Vec::new();
                let mut offset = 0usize;

                while !stop.load(Ordering::SeqCst) {
                    if paused.load(Ordering::SeqCst) {
                        let _ = client.Stop();
                        while paused.load(Ordering::SeqCst) && !stop.load(Ordering::SeqCst) {
                            thread::sleep(Duration::from_millis(25));
                        }
                        if stop.load(Ordering::SeqCst) {
                            break;
                        }
                        let _ = client.Start();
                    }

                    if offset >= pending.len() {
                        pending.clear();
                        offset = 0;
                        match format.next_packet() {
                            Ok(packet) => {
                                if packet.track_id() != track_id {
                                    continue;
                                }
                                match decoder.decode(&packet) {
                                    Ok(decoded) => {
                                        pending = decode_to_interleaved_i16(decoded, ch_usize);
                                    }
                                    Err(SymphoniaError::DecodeError(_)) => continue,
                                    Err(_) => break,
                                }
                            }
                            Err(_) => break,
                        }
                        if pending.is_empty() {
                            continue;
                        }
                    }

                    let Ok(padding) = client.GetCurrentPadding() else {
                        dead.store(true, Ordering::SeqCst);
                        break;
                    };
                    let avail = buffer_frames.saturating_sub(padding) as usize;
                    if avail == 0 {
                        thread::sleep(Duration::from_millis(5));
                        continue;
                    }

                    let rem_frames = (pending.len() - offset) / ch_usize;
                    let to_write = avail.min(rem_frames);
                    if to_write == 0 {
                        continue;
                    }

                    let Ok(ptr) = render_client.GetBuffer(to_write as u32) else {
                        dead.store(true, Ordering::SeqCst);
                        break;
                    };
                    let sample_count = to_write * ch_usize;
                    let src_bytes = std::slice::from_raw_parts(
                        pending[offset..offset + sample_count].as_ptr() as *const u8,
                        sample_count * 2,
                    );
                    std::ptr::copy_nonoverlapping(src_bytes.as_ptr(), ptr, src_bytes.len());
                    let _ = render_client.ReleaseBuffer(to_write as u32, 0);
                    offset += sample_count;
                }

                let _ = client.Stop();
            }
        });

        Ok(info)
    }
}

#[tauri::command]
pub fn list_windows_audio_endpoints() -> Result<Vec<AudioEndpointInfo>, String> {
    #[cfg(windows)]
    {
        imp::list_endpoints()
    }
    #[cfg(not(windows))]
    {
        Ok(Vec::new())
    }
}

#[tauri::command]
pub fn check_wasapi_exclusive_support(
    device_id: Option<String>,
    sample_rate: u32,
    channels: u16,
    bits_per_sample: u16,
) -> Result<ExclusiveProbeResult, String> {
    #[cfg(windows)]
    {
        imp::probe_exclusive(device_id, sample_rate, channels, bits_per_sample)
    }
    #[cfg(not(windows))]
    {
        Ok(ExclusiveProbeResult {
            exclusive_supported: false,
            fallback_to_shared: true,
            detail: "Disponible uniquement sous Windows".to_string(),
        })
    }
}

#[tauri::command]
pub fn wasapi_play(url: String, cookie: Option<String>, device_id: Option<String>) -> Result<String, String> {
    #[cfg(windows)]
    {
        imp::play_url(url, cookie, device_id)
    }
    #[cfg(not(windows))]
    {
        let _ = (url, cookie, device_id);
        Err("WASAPI Exclusif disponible uniquement sous Windows".to_string())
    }
}

#[tauri::command]
pub fn wasapi_set_paused(paused: bool) {
    #[cfg(windows)]
    {
        imp::set_paused(paused);
    }
    #[cfg(not(windows))]
    {
        let _ = paused;
    }
}

#[tauri::command]
pub fn wasapi_stop() {
    #[cfg(windows)]
    {
        imp::stop_playback();
    }
    #[cfg(not(windows))]
    {
        let _ = ();
    }
}

/// Relance la dernière lecture WASAPI Exclusif (après veille / débranchement).
pub fn retry_last() -> Result<String, String> {
    #[cfg(windows)]
    {
        imp::retry_last()
    }
    #[cfg(not(windows))]
    {
        Err("WASAPI Exclusif disponible uniquement sous Windows".to_string())
    }
}
