#![cfg(target_os = "windows")]

// Intégration SMTC (System Media Transport Controls) : Galaxie apparaît
// dans l'overlay média de Windows (flyout volume, panneau Game Bar) avec
// titre, artiste, pochette et boutons Play/Pause/Précédent/Suivant.

use std::sync::OnceLock;
use tauri::{Emitter, Manager};
use windows::core::{factory, HSTRING};
use windows::Foundation::{TypedEventHandler, Uri};
use windows::Media::{
    MediaPlaybackStatus, MediaPlaybackType,
    SystemMediaTransportControls, SystemMediaTransportControlsButton,
    SystemMediaTransportControlsButtonPressedEventArgs,
};
use windows::Storage::Streams::RandomAccessStreamReference;
use windows::Win32::Foundation::HWND;
use windows::Win32::System::WinRT::ISystemMediaTransportControlsInterop;

static SMTC: OnceLock<SystemMediaTransportControls> = OnceLock::new();

pub fn init(app: &tauri::AppHandle) {
    let Some(window) = app.get_webview_window("main") else {
        return;
    };
    // HWND brut : évite tout conflit de version du crate `windows` entre
    // tauri (HWND de tauri) et notre dépendance windows 0.58.
    let Ok(hwnd_raw) = window.hwnd().map(|h| h.0) else {
        return;
    };

    unsafe {
        let interop: ISystemMediaTransportControlsInterop =
            match factory::<SystemMediaTransportControls, ISystemMediaTransportControlsInterop>() {
                Ok(i) => i,
                Err(_) => return,
            };
        // windows 0.62 : GetForWindow<T> est générique sur le type de retour
        let smtc: SystemMediaTransportControls =
            match interop.GetForWindow(HWND(hwnd_raw)) {
                Ok(c) => c,
                Err(_) => return,
            };

        let _ = smtc.SetIsEnabled(true);
        let _ = smtc.SetIsPlayEnabled(true);
        let _ = smtc.SetIsPauseEnabled(true);
        let _ = smtc.SetIsNextEnabled(true);
        let _ = smtc.SetIsPreviousEnabled(true);

        // Boutons de l'overlay média → mêmes actions que le tray / clavier
        let app_handle = app.clone();
        let handler =
            TypedEventHandler::<SystemMediaTransportControls, SystemMediaTransportControlsButtonPressedEventArgs>::new(
                move |_sender, args| {
                    // windows 0.62 : les paramètres de handler sont des Ref<'_, T>
                    if let Some(args) = args.as_ref() {
                        if let Ok(btn) = args.Button() {
                            let action = match btn {
                                SystemMediaTransportControlsButton::Play => Some("play-pause"),
                                SystemMediaTransportControlsButton::Pause => Some("play-pause"),
                                SystemMediaTransportControlsButton::Next => Some("next"),
                                SystemMediaTransportControlsButton::Previous => Some("prev"),
                                _ => None,
                            };
                            if let Some(act) = action {
                                let _ = app_handle.emit("galaxie://media-action", act);
                            }
                        }
                    }
                    Ok(())
                },
            );
        let _ = smtc.ButtonPressed(&handler);

        let _ = SMTC.set(smtc);
    }
}

pub fn update_track(title: &str, artist: &str, album: &str, cover_url: &str, playing: bool) {
    let Some(smtc) = SMTC.get() else { return };
    unsafe {
        let _ = smtc.SetPlaybackStatus(if playing {
            MediaPlaybackStatus::Playing
        } else {
            MediaPlaybackStatus::Paused
        });

        let Ok(du) = smtc.DisplayUpdater() else { return };
        let _ = du.SetType(MediaPlaybackType::Music);
        if let Ok(mp) = du.MusicProperties() {
            let _ = mp.SetTitle(&HSTRING::from(title));
            let _ = mp.SetArtist(&HSTRING::from(artist));
            let _ = mp.SetAlbumTitle(&HSTRING::from(album));
        }
        if !cover_url.is_empty() {
            if let Ok(uri) = Uri::CreateUri(&HSTRING::from(cover_url)) {
                if let Ok(thumb) = RandomAccessStreamReference::CreateFromUri(&uri) {
                    let _ = du.SetThumbnail(&thumb);
                }
            }
        }
        let _ = du.Update();
    }
}
