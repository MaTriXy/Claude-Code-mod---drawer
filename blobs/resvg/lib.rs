//! lib.rs — resvg behind a C ABI, for a wasm host that speaks numbers.
//!
//! The host writes bytes into memory it asked `alloc` for and hands over
//! the pointer and the length. `font` adds a face to the faces every
//! family resolves to; `parse` reads one SVG and keeps its tree; `width`
//! and `height` are that tree's size in CSS pixels; `render` paints it
//! into a pixmap of the size asked for, scaled to fit it, and answers the
//! pixmap's pixels — RGBA, premultiplied, row after row — which stay put
//! until the next call. An error is a zero or a null, and `error_ptr` and
//! `error_len` say what it was.

use std::cell::RefCell;
use std::sync::Arc;

use resvg::tiny_skia;
use resvg::usvg;

#[derive(Default)]
struct State {
    fonts: usvg::fontdb::Database,
    family: Option<String>,
    tree: Option<usvg::Tree>,
    pixels: Vec<u8>,
    error: String,
}

thread_local! {
    static STATE: RefCell<State> = RefCell::new(State::default());
}

fn bytes<'a>(ptr: *const u8, len: usize) -> &'a [u8] {
    if len == 0 {
        return &[];
    }
    unsafe { std::slice::from_raw_parts(ptr, len) }
}

/// alloc is `len` bytes for the host to write into, kept until `dealloc`.
#[no_mangle]
pub extern "C" fn alloc(len: usize) -> *mut u8 {
    let mut v = Vec::<u8>::with_capacity(len.max(1));
    let p = v.as_mut_ptr();
    std::mem::forget(v);
    p
}

/// dealloc gives back what `alloc` handed out.
#[no_mangle]
pub extern "C" fn dealloc(ptr: *mut u8, len: usize) {
    unsafe { drop(Vec::from_raw_parts(ptr, 0, len.max(1))) }
}

/// font adds a face. The first face's family is what every generic family
/// — serif, sans-serif, monospace, cursive, fantasy — and every family
/// nobody has resolves to. 1 where it read as a font, 0 where not.
#[no_mangle]
pub extern "C" fn font(ptr: *const u8, len: usize) -> u32 {
    STATE.with(|s| {
        let mut s = s.borrow_mut();
        let ids = s.fonts.load_font_source(usvg::fontdb::Source::Binary(Arc::new(bytes(ptr, len).to_vec())));
        let Some(id) = ids.first() else {
            s.error = "not a font".into();
            return 0;
        };
        if s.family.is_none() {
            let name = s.fonts.face(*id).and_then(|f| f.families.first().map(|(n, _)| n.clone()));
            if let Some(name) = name {
                s.fonts.set_serif_family(name.clone());
                s.fonts.set_sans_serif_family(name.clone());
                s.fonts.set_monospace_family(name.clone());
                s.fonts.set_cursive_family(name.clone());
                s.fonts.set_fantasy_family(name.clone());
                s.family = Some(name);
            }
        }
        1
    })
}

/// parse reads one SVG and keeps its tree for `render`. Text that does
/// not say how big it is, is 16 px: CSS's medium, which pikchr's
/// font-size:initial means. 1 where it read, 0 where not.
#[no_mangle]
pub extern "C" fn parse(ptr: *const u8, len: usize) -> u32 {
    STATE.with(|s| {
        let mut s = s.borrow_mut();
        let mut opt = usvg::Options::default();
        opt.font_size = 16.0;
        if let Some(f) = &s.family {
            opt.font_family = f.clone();
        }
        opt.fontdb = Arc::new(s.fonts.clone());
        match usvg::Tree::from_data(bytes(ptr, len), &opt) {
            Ok(t) => {
                s.tree = Some(t);
                1
            }
            Err(e) => {
                s.tree = None;
                s.error = e.to_string();
                0
            }
        }
    })
}

/// width is the parsed tree's width in CSS pixels; zero with none parsed.
#[no_mangle]
pub extern "C" fn width() -> f32 {
    STATE.with(|s| s.borrow().tree.as_ref().map_or(0.0, |t| t.size().width()))
}

/// height is the parsed tree's height in CSS pixels; zero with none parsed.
#[no_mangle]
pub extern "C" fn height() -> f32 {
    STATE.with(|s| s.borrow().tree.as_ref().map_or(0.0, |t| t.size().height()))
}

/// render paints the parsed tree into a w×h pixmap, scaled to fit it and
/// keeping its aspect, on a clear ground. The pixels, or null.
#[no_mangle]
pub extern "C" fn render(w: u32, h: u32) -> *const u8 {
    STATE.with(|s| {
        let mut s = s.borrow_mut();
        let Some(tree) = s.tree.as_ref() else {
            s.error = "no picture parsed".into();
            return std::ptr::null();
        };
        let Some(mut pm) = tiny_skia::Pixmap::new(w, h) else {
            s.error = format!("{w}x{h} is not a picture size");
            return std::ptr::null();
        };
        let size = tree.size();
        let k = (w as f32 / size.width()).min(h as f32 / size.height());
        resvg::render(tree, tiny_skia::Transform::from_scale(k, k), &mut pm.as_mut());
        s.pixels = pm.take();
        s.pixels.as_ptr()
    })
}

/// error_ptr and error_len are the last error's words, UTF-8.
#[no_mangle]
pub extern "C" fn error_ptr() -> *const u8 {
    STATE.with(|s| s.borrow().error.as_ptr())
}

#[no_mangle]
pub extern "C" fn error_len() -> usize {
    STATE.with(|s| s.borrow().error.len())
}
