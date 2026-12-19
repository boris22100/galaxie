mod wasapi_exclusive;

#[cfg(target_os = "windows")]
mod win_thumbbar;

use tauri::Emitter;
use tauri_plugin_notification::NotificationExt;

#[tauri::command]
fn set_window_title(app: tauri::AppHandle, title: String) {
    #[cfg(desktop)]
    {
        use tauri::Manager;
        if let Some(w) = app.get_webview_window("main") {
            let _ = w.set_title(&title);
        }
    }
}

#[tauri::command]
fn notify_track(app: tauri::AppHandle, title: String, artist: String) {
    let _ = app
        .notification()
        .builder()
        .title(&title)
        .body(&artist)
        .show();
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let mut builder = tauri::Builder::default()
        .plugin(tauri_plugin_notification::init())
        .invoke_handler(tauri::generate_handler![notify_track, set_window_title,
            wasapi_exclusive::list_windows_audio_endpoints,
            wasapi_exclusive::check_wasapi_exclusive_support,
            wasapi_exclusive::wasapi_stop,
            wasapi_exclusive::wasapi_set_paused,
            wasapi_exclusive::wasapi_play,]);

    #[cfg(desktop)]
    {
        use tauri::menu::{Menu, MenuItem};
        use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
        use tauri::Manager;
        use tauri_plugin_global_shortcut::{Code, GlobalShortcutExt, Shortcut, ShortcutState};

        builder = builder
            .plugin(
                tauri_plugin_global_shortcut::Builder::new()
                    .with_handler(|app, shortcut, event| {
                        if event.state() != ShortcutState::Pressed {
                            return;
                        }
                        let action = if shortcut.matches(tauri_plugin_global_shortcut::Modifiers::empty(), Code::MediaPlayPause) {
                            Some("play-pause")
                        } else if shortcut.matches(tauri_plugin_global_shortcut::Modifiers::empty(), Code::MediaTrackNext) {
                            Some("next")
                        } else if shortcut.matches(tauri_plugin_global_shortcut::Modifiers::empty(), Code::MediaTrackPrevious) {
                            Some("prev")
                        } else {
                            None
                        };
                        if let Some(act) = action {
                            let _ = app.emit("galaxie://media-action", act);
                        }
                    })
                    .build(),
            )
            .setup(|app| {
                // Raccourcis média globaux (non bloquant si déjà pris par le système)
                let _ = app.global_shortcut().register(Shortcut::new(None, Code::MediaPlayPause));
                let _ = app.global_shortcut().register(Shortcut::new(None, Code::MediaTrackNext));
                let _ = app.global_shortcut().register(Shortcut::new(None, Code::MediaTrackPrevious));

                // System Tray
                let show_i = MenuItem::with_id(app, "show", "Afficher / Masquer", true, None::<&str>)?;
                let play_i = MenuItem::with_id(app, "play-pause", "Lecture / Pause", true, None::<&str>)?;
                let next_i = MenuItem::with_id(app, "next", "Piste suivante", true, None::<&str>)?;
                let prev_i = MenuItem::with_id(app, "prev", "Piste précédente", true, None::<&str>)?;
                let quit_i = MenuItem::with_id(app, "quit", "Quitter Galaxie", true, None::<&str>)?;
                let menu = Menu::with_items(app, &[&show_i, &play_i, &next_i, &prev_i, &quit_i])?;

                let mut tray = TrayIconBuilder::new()
                    .menu(&menu)
                    .tooltip("Galaxie")
                    .on_menu_event(|app, event| match event.id.as_ref() {
                        "show" => {
                            if let Some(w) = app.get_webview_window("main") {
                                if w.is_visible().unwrap_or(false) {
                                    let _ = w.hide();
                                } else {
                                    let _ = w.show();
                                    let _ = w.set_focus();
                                }
                            }
                        }
                        "play-pause" | "next" | "prev" => {
                            let _ = app.emit("galaxie://media-action", event.id.as_ref());
                        }
                        "quit" => app.exit(0),
                        _ => {}
                    })
                    .on_tray_icon_event(|tray, event| {
                        if let TrayIconEvent::Click {
                            button: MouseButton::Left,
                            button_state: MouseButtonState::Up,
                            ..
                        } = event
                        {
                            if let Some(w) = tray.app_handle().get_webview_window("main") {
                                let _ = w.show();
                                let _ = w.set_focus();
                            }
                        }
                    });

                if let Some(icon) = app.default_window_icon() {
                    tray = tray.icon(icon.clone());
                }
                let _ = tray.build(app)?;
                #[cfg(target_os = "windows")]
                win_thumbbar::attach(app.handle());
                Ok(())
            })
            .on_window_event(|window, event| {
                if let tauri::WindowEvent::CloseRequested { api, .. } = event {
                    let _ = window.hide();
                    api.prevent_close();
                }
            });
    }

    builder
        .run(tauri::generate_context!())
        .expect("error while running Galaxie desktop");
}
