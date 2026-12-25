mod wasapi_exclusive;

#[cfg(target_os = "windows")]
mod win_smtc;

#[cfg(target_os = "windows")]
mod win_thumbbar;

use std::sync::atomic::{AtomicBool, Ordering};
use tauri::Emitter;
use tauri_plugin_notification::NotificationExt;

/// Fermer la fenêtre = réduire au tray (activé par défaut,
/// piloté par la case « Bureau » des Paramètres côté web).
static CLOSE_TO_TRAY: AtomicBool = AtomicBool::new(true);

#[tauri::command]
fn set_window_title(app: tauri::AppHandle, title: String) {
    #[cfg(desktop)]
    {
        use tauri::Manager;
        if let Some(w) = app.get_webview_window("main") {
            let _ = w.set_title(&title);
        }
    }
    #[cfg(not(desktop))]
    let _ = (app, title);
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

#[tauri::command]
fn set_close_to_tray(enabled: bool) {
    CLOSE_TO_TRAY.store(enabled, Ordering::SeqCst);
}

#[tauri::command]
fn get_close_to_tray() -> bool {
    CLOSE_TO_TRAY.load(Ordering::SeqCst)
}

#[tauri::command]
fn autostart_set(app: tauri::AppHandle, enabled: bool) -> Result<(), String> {
    #[cfg(desktop)]
    {
        use tauri_plugin_autostart::ManagerExt;
        let al = app.autolaunch();
        if enabled {
            al.enable().map_err(|e| e.to_string())
        } else {
            al.disable().map_err(|e| e.to_string())
        }
    }
    #[cfg(not(desktop))]
    {
        let _ = (app, enabled);
        Err("Disponible uniquement sur desktop".to_string())
    }
}

#[tauri::command]
fn autostart_is_enabled(app: tauri::AppHandle) -> bool {
    #[cfg(desktop)]
    {
        use tauri_plugin_autostart::ManagerExt;
        app.autolaunch().is_enabled().unwrap_or(false)
    }
    #[cfg(not(desktop))]
    {
        let _ = app;
        false
    }
}

/// Vérifie la dernière release GitHub et renvoie le tag si plus récent.
#[tauri::command]
fn check_desktop_update() -> Result<Option<String>, String> {
    #[cfg(desktop)]
    {
        let current = env!("CARGO_PKG_VERSION");
        let client = reqwest::blocking::Client::builder()
            .timeout(std::time::Duration::from_secs(8))
            .user_agent("Galaxie-Desktop")
            .build()
            .map_err(|e| e.to_string())?;
        let res: serde_json::Value = client
            .get("https://api.github.com/repos/boris22100/galaxie/releases/latest")
            .header("Accept", "application/vnd.github+json")
            .send()
            .map_err(|e| e.to_string())?
            .json()
            .map_err(|e| e.to_string())?;
        let tag = res["tag_name"]
            .as_str()
            .unwrap_or("")
            .trim_start_matches('v')
            .to_string();
        if version_newer(&tag, current) {
            Ok(Some(tag))
        } else {
            Ok(None)
        }
    }
    #[cfg(not(desktop))]
    {
        Ok(None)
    }
}

fn version_newer(latest: &str, current: &str) -> bool {
    let parse = |s: &str| -> Vec<u64> {
        s.split('.')
            .map(|p| {
                p.chars()
                    .filter(|c| c.is_ascii_digit())
                    .collect::<String>()
                    .parse()
                    .unwrap_or(0)
            })
            .collect()
    };
    let l = parse(latest);
    let c = parse(current);
    for i in 0..3 {
        let a = l.get(i).copied().unwrap_or(0);
        let b = c.get(i).copied().unwrap_or(0);
        if a != b {
            return a > b;
        }
    }
    false
}

/// Synchronise les System Media Transport Controls de Windows
/// (overlay média, pochette, titre) — no-op sur les autres OS.
#[tauri::command]
fn smtc_update_track(title: String, artist: String, album: String, cover_url: String, playing: bool) {
    #[cfg(target_os = "windows")]
    win_smtc::update_track(&title, &artist, &album, &cover_url, playing);
    #[cfg(not(target_os = "windows"))]
    let _ = (title, artist, album, cover_url, playing);
}

/// Relance la dernière lecture WASAPI Exclusif (après veille / débranchement).
#[tauri::command]
fn wasapi_retry_last() -> Result<String, String> {
    #[cfg(windows)]
    {
        wasapi_exclusive::retry_last()
    }
    #[cfg(not(windows))]
    {
        Err("WASAPI Exclusif disponible uniquement sous Windows".to_string())
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    let mut builder = tauri::Builder::default();

    // Instance unique : un second lancement ramène au premier (doit être
    // le premier plugin enregistré).
    #[cfg(desktop)]
    {
        builder = builder.plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            use tauri::Manager;
            if let Some(w) = app.get_webview_window("main") {
                let _ = w.show();
                let _ = w.set_focus();
            }
        }));
    }

    builder = builder
        .plugin(tauri_plugin_notification::init())
        .invoke_handler(tauri::generate_handler![
            notify_track,
            set_window_title,
            set_close_to_tray,
            get_close_to_tray,
            autostart_set,
            autostart_is_enabled,
            check_desktop_update,
            smtc_update_track,
            wasapi_retry_last,
            wasapi_exclusive::list_windows_audio_endpoints,
            wasapi_exclusive::check_wasapi_exclusive_support,
            wasapi_exclusive::wasapi_stop,
            wasapi_exclusive::wasapi_set_paused,
            wasapi_exclusive::wasapi_play,
        ]);

    #[cfg(desktop)]
    {
        builder = builder.plugin(tauri_plugin_window_state::Builder::default().build());
        builder = builder.plugin(tauri_plugin_autostart::init(
            tauri_plugin_autostart::MacosLauncher::LaunchAgent,
            None,
        ));
        builder = builder.plugin(tauri_plugin_deep_link::init());
    }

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

                // Deep link galaxie:// (pré-remplissage du serveur)
                #[cfg(desktop)]
                {
                    use tauri_plugin_deep_link::DeepLinkExt;
                    let _ = app.deep_link().register("galaxie");
                    let handle = app.handle().clone();
                    app.deep_link().on_open_url(move |event| {
                        if let Some(url) = event.urls().first() {
                            let _ = handle.emit("galaxie://open-url", url.to_string());
                        }
                    });
                }

                // SMTC Windows (overlay média système)
                #[cfg(target_os = "windows")]
                win_smtc::init(app.handle());

                // System Tray — ne doit jamais bloquer le démarrage
                // (sur certains Linux sans appindicator, l'icône échoue).
                let tray_result: Result<(), Box<dyn std::error::Error>> = (|| {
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
                    tray.build(app)?;
                    Ok(())
                })();
                if let Err(e) = tray_result {
                    eprintln!("Tray indisponible (non bloquant) : {e}");
                }
                #[cfg(target_os = "windows")]
                win_thumbbar::attach(app.handle());
                Ok(())
            })
            .on_window_event(|window, event| {
                if let tauri::WindowEvent::CloseRequested { api, .. } = event {
                    if CLOSE_TO_TRAY.load(Ordering::SeqCst) {
                        // Mémoriser la géométrie avant de masquer
                        #[cfg(desktop)]
                        {
                            use tauri_plugin_window_state::{AppHandleExt, StateFlags};
                            let _ = window.app_handle().save_window_state(StateFlags::all());
                        }
                        #[cfg(not(desktop))]
                        let _ = window;
                        let _ = window.hide();
                        api.prevent_close();
                    }
                }
            });
    }

    builder
        .run(tauri::generate_context!())
        .expect("error while running Galaxie desktop");
}
