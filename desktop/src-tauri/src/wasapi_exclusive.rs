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
    use std::mem;
    use windows::core::{PCWSTR, PWSTR};
    use windows::Win32::Foundation::{CoTaskMemFree, S_OK};
    use windows::Win32::Media::Audio::{
        eConsole, eRender, IAudioClient, IMMDevice, IMMDeviceCollection, IMMDeviceEnumerator,
        MMDeviceEnumerator, AUDCLNT_SHAREMODE_EXCLUSIVE, DEVICE_STATE_ACTIVE, WAVEFORMATEX,
        WAVE_FORMAT_PCM,
    };
    use windows::Win32::Media::Multimedia::PKEY_Device_FriendlyName;
    use windows::Win32::System::Com::StructuredStorage::PropVariantClear;
    use windows::Win32::System::Com::{
        CoCreateInstance, CoInitializeEx, CoUninitialize, CLSCTX_ALL, COINIT_MULTITHREADED,
        STGM_READ,
    };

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
        let Ok(mut prop) = store.GetValue(&PKEY_Device_FriendlyName) else {
            return "Périphérique audio Windows".to_string();
        };
        let name = if !prop.Anonymous.Anonymous.pwszVal.is_null() {
            prop.Anonymous.Anonymous.pwszVal
                .to_string()
                .unwrap_or_else(|_| "Périphérique audio Windows".to_string())
        } else {
            "Périphérique audio Windows".to_string()
        };
        let _ = PropVariantClear(&mut prop);
        name
    }

    unsafe fn read_device_id(device: &IMMDevice) -> String {
        let Ok(id_ptr): Result<PWSTR, _> = device.GetId() else {
            return String::new();
        };
        let id = id_ptr.to_string().unwrap_or_default();
        CoTaskMemFree(Some(id_ptr.0 as *const _));
        id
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

            let device = match device_id.as_deref().map(str::trim).filter(|s| !s.is_empty()) {
                Some(id) => {
                    let wide: Vec<u16> = id.encode_utf16().chain(std::iter::once(0)).collect();
                    enumerator
                        .GetDevice(PCWSTR(wide.as_ptr()))
                        .map_err(|e| format!("GetDevice: {e}"))?
                }
                None => enumerator
                    .GetDefaultAudioEndpoint(eRender, eConsole)
                    .map_err(|e| format!("GetDefaultAudioEndpoint: {e}"))?,
            };

            let client: IAudioClient = device
                .Activate(CLSCTX_ALL, None)
                .map_err(|e| format!("Activate(IAudioClient): {e}"))?;

            let block_align = channels * (bits_per_sample / 8);
            let avg_bytes_per_sec = sample_rate * u32::from(block_align);
            let mut fmt: WAVEFORMATEX = mem::zeroed();
            fmt.wFormatTag = WAVE_FORMAT_PCM as u16;
            fmt.nChannels = channels;
            fmt.nSamplesPerSec = sample_rate;
            fmt.nAvgBytesPerSec = avg_bytes_per_sec;
            fmt.nBlockAlign = block_align;
            fmt.wBitsPerSample = bits_per_sample;
            fmt.cbSize = 0;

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
