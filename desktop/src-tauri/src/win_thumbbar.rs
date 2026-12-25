#![cfg(target_os = "windows")]

use std::sync::OnceLock;
use tauri::{AppHandle, Emitter, Manager};
use windows::Win32::Foundation::{HWND, LPARAM, LRESULT, WPARAM};
use windows::Win32::Graphics::Gdi::{
    CreateBitmap, DeleteObject, HBITMAP, HGDIOBJ,
};
use windows::Win32::System::Com::{CoCreateInstance, CLSCTX_INPROC_SERVER};
use windows::Win32::UI::Shell::{
    DefSubclassProc, ITaskbarList3, SetWindowSubclass, TaskbarList, THBF_ENABLED, THB_FLAGS,
    THB_ICON, THB_TOOLTIP, THUMBBUTTON,
};
use windows::Win32::UI::WindowsAndMessaging::{
    CreateIconIndirect, ICONINFO, HICON, WM_COMMAND,
};

const ID_PREV: u32 = 4001;
const ID_PLAY_PAUSE: u32 = 4002;
const ID_NEXT: u32 = 4003;
const THBN_CLICKED: u16 = 0x1800;

static APP_HANDLE: OnceLock<AppHandle> = OnceLock::new();

fn make_icon(kind: u8) -> HICON {
    // Icône 16x16 RGBA blanche sur fond transparent
    let mut pixels = vec![0u8; 16 * 16 * 4];
    let mut set_px = |x: usize, y: usize| {
        if x < 16 && y < 16 {
            let i = (y * 16 + x) * 4;
            pixels[i] = 240;     // B
            pixels[i + 1] = 248; // G
            pixels[i + 2] = 248; // R
            pixels[i + 3] = 255; // A
        }
    };

    match kind {
        0 => {
            // Précédent : barre gauche + triangle vers la gauche
            for y in 3..13 {
                set_px(3, y);
                set_px(4, y);
            }
            for dy in 0..5 {
                for x in (6 + dy)..13 {
                    set_px(x, 7 - dy);
                    set_px(x, 8 + dy);
                }
            }
        }
        1 => {
            // Lecture / Pause : triangle Play + barre Pause compacte
            for dy in 0..5 {
                for x in 3..(9 - dy) {
                    set_px(x, 7 - dy);
                    set_px(x, 8 + dy);
                }
            }
            for y in 3..13 {
                set_px(11, y);
                set_px(12, y);
            }
        }
        _ => {
            // Suivant : triangle vers la droite + barre droite
            for dy in 0..5 {
                for x in 3..(10 - dy) {
                    set_px(x, 7 - dy);
                    set_px(x, 8 + dy);
                }
            }
            for y in 3..13 {
                set_px(11, y);
                set_px(12, y);
            }
        }
    }

    unsafe {
        let color_bmp: HBITMAP = CreateBitmap(16, 16, 1, 32, Some(pixels.as_ptr() as *const _));
        let mask_data = vec![0u8; 16 * 2];
        let mask_bmp: HBITMAP = CreateBitmap(16, 16, 1, 1, Some(mask_data.as_ptr() as *const _));
        let info = ICONINFO {
            fIcon: true.into(),
            xHotspot: 0,
            yHotspot: 0,
            hbmMask: mask_bmp,
            hbmColor: color_bmp,
        };
        let icon = CreateIconIndirect(&info).unwrap_or_default();
        // windows 0.62 : DeleteObject prend HGDIOBJ (HBITMAP n'est plus coercible)
        let _ = DeleteObject(HGDIOBJ(color_bmp.0));
        let _ = DeleteObject(HGDIOBJ(mask_bmp.0));
        icon
    }
}

fn fill_tooltip(dst: &mut [u16; 260], text: &str) {
    for (i, ch) in text.encode_utf16().take(259).enumerate() {
        dst[i] = ch;
    }
}

unsafe extern "system" fn subclass_proc(
    hwnd: HWND,
    msg: u32,
    wparam: WPARAM,
    lparam: LPARAM,
    _uid: usize,
    _ref_data: usize,
) -> LRESULT {
    if msg == WM_COMMAND {
        let hi = ((wparam.0 >> 16) & 0xffff) as u16;
        let lo = (wparam.0 & 0xffff) as u32;
        if hi == THBN_CLICKED {
            let act = match lo {
                ID_PREV => Some("prev"),
                ID_PLAY_PAUSE => Some("play-pause"),
                ID_NEXT => Some("next"),
                _ => None,
            };
            if let (Some(action), Some(app)) = (act, APP_HANDLE.get()) {
                let _ = app.emit("galaxie://media-action", action);
            }
            return LRESULT(0);
        }
    }
    DefSubclassProc(hwnd, msg, wparam, lparam)
}

pub fn attach(app: &AppHandle) {
    let _ = APP_HANDLE.set(app.clone());
    let Some(win) = app.get_webview_window("main") else {
        return;
    };
    let Ok(raw_hwnd) = win.hwnd() else {
        return;
    };
    let hwnd = HWND(raw_hwnd.0);

    unsafe {
        let _ = SetWindowSubclass(hwnd, Some(subclass_proc), 1, 0);
        if let Ok(taskbar) = CoCreateInstance::<_, ITaskbarList3>(&TaskbarList, None, CLSCTX_INPROC_SERVER) {
            let _ = taskbar.HrInit();
            let mut b_prev = THUMBBUTTON {
                dwMask: THB_ICON | THB_TOOLTIP | THB_FLAGS,
                iId: ID_PREV,
                hIcon: make_icon(0),
                dwFlags: THBF_ENABLED,
                ..Default::default()
            };
            fill_tooltip(&mut b_prev.szTip, "Piste précédente");

            let mut b_play = THUMBBUTTON {
                dwMask: THB_ICON | THB_TOOLTIP | THB_FLAGS,
                iId: ID_PLAY_PAUSE,
                hIcon: make_icon(1),
                dwFlags: THBF_ENABLED,
                ..Default::default()
            };
            fill_tooltip(&mut b_play.szTip, "Lecture / Pause");

            let mut b_next = THUMBBUTTON {
                dwMask: THB_ICON | THB_TOOLTIP | THB_FLAGS,
                iId: ID_NEXT,
                hIcon: make_icon(2),
                dwFlags: THBF_ENABLED,
                ..Default::default()
            };
            fill_tooltip(&mut b_next.szTip, "Piste suivante");

            let buttons = [b_prev, b_play, b_next];
            let _ = taskbar.ThumbBarAddButtons(hwnd, &buttons);
        }
    }
}
