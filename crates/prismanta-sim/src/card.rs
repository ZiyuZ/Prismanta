use crate::{SimEngine, SimError, SimLang};
use prismanta_lut::library::{self, Layout};
use std::collections::HashMap;
use std::{
    cell::RefCell,
    ffi::{CStr, c_char},
    fs,
    io::{Read, Write},
    path::{Path, PathBuf},
};

// The simulator has one global camera. All calls run on the same UI thread.
thread_local! { static PREVIEW:RefCell<Option<HashMap<String,Vec<u8>>>>=const {RefCell::new(None)}; static CARD:RefCell<Option<PathBuf>>=const {RefCell::new(None)}; }
type ReadResource = unsafe extern "C" fn(*const c_char, *mut u8, usize) -> i32;
type WriteLayout = unsafe extern "C" fn(*const c_char, *const u8, usize) -> i32;
pub(super) type Mount = unsafe extern "C" fn(ReadResource, WriteLayout) -> i32;

fn resolve(name: &str, write: bool) -> Option<PathBuf> {
    let layout = matches!(name, "USER0.DAT" | "USER1.DAT");
    let resource = name
        .strip_suffix(".LUT")
        .is_some_and(|s| s.len() == 8 && s.bytes().all(|b| b.is_ascii_hexdigit()));
    if !layout && (write || (!resource && name != library::INDEX)) {
        return None;
    }
    CARD.with_borrow(|dir| dir.as_ref().map(|p| p.join(name)))
}
unsafe extern "C" fn read(name: *const c_char, buf: *mut u8, len: usize) -> i32 {
    if name.is_null() || buf.is_null() || len > 128 * 1024 {
        return -1;
    }
    // SAFETY: the bundled DLL provides a terminated leaf and a writable slice for this call only.
    let Ok(leaf) = unsafe { CStr::from_ptr(name) }.to_str() else {
        return -1;
    };
    if let Some(result) = PREVIEW.with_borrow(|card| {
        card.as_ref().map(|files| {
            let Some(data) = files.get(leaf).filter(|d| d.len() <= len) else {
                return -1;
            };
            unsafe { std::ptr::copy_nonoverlapping(data.as_ptr(), buf, data.len()) };
            data.len() as i32
        })
    }) {
        return result;
    }
    let Some(path) = resolve(leaf, false) else {
        return -1;
    };
    let Ok(mut f) = fs::File::open(path) else {
        return -1;
    };
    let Ok(meta) = f.metadata() else {
        return -1;
    };
    if meta.len() > len as u64 {
        return -1;
    }
    let n = meta.len() as usize;
    let dst = unsafe { std::slice::from_raw_parts_mut(buf, n) };
    if f.read_exact(dst).is_err() {
        return -1;
    }
    n as i32
}
unsafe extern "C" fn write(name: *const c_char, buf: *const u8, len: usize) -> i32 {
    if name.is_null() || buf.is_null() || !(24..=65536).contains(&len) {
        return -1;
    }
    // SAFETY: firmware retains ownership of both buffers throughout the synchronous write.
    let Ok(leaf) = unsafe { CStr::from_ptr(name) }.to_str() else {
        return -1;
    };
    if !matches!(leaf, "USER0.DAT" | "USER1.DAT") {
        return -1;
    }
    let data = unsafe { std::slice::from_raw_parts(buf, len) };
    if PREVIEW.with_borrow_mut(|card| {
        card.as_mut()
            .map(|files| files.insert(leaf.to_owned(), data.to_vec()))
            .is_some()
    }) {
        return len as i32;
    }
    let Some(path) = resolve(leaf, true) else {
        return -1;
    };
    let revision = u32::from_le_bytes(data[4..8].try_into().unwrap());
    let Some(root) = path.parent().and_then(Path::parent) else {
        return -1;
    };
    if !matches!(Layout::read(root),Ok(Some(current)) if current.revision.checked_add(1)==Some(revision))
    {
        return -1;
    }
    let tmp = path.with_extension(format!("{}.TMP", std::process::id()));
    let Ok(mut f) = fs::OpenOptions::new()
        .create_new(true)
        .write(true)
        .open(&tmp)
    else {
        return -1;
    };
    let result = f.write_all(data).and_then(|_| f.sync_all());
    drop(f);
    if result.and_then(|_| fs::rename(&tmp, path)).is_err() {
        let _ = fs::remove_file(tmp);
        return -1;
    }
    len as i32
}

pub(super) fn demo_root(lang: SimLang) -> Result<(PathBuf, SimLang), SimError> {
    seed_card("sim-card", lang)
}

pub fn seed(name: &str) -> Result<PathBuf, SimError> {
    seed_card(name, SimLang::Chinese).map(|(path, _)| path)
}

fn seed_card(name: &str, lang: SimLang) -> Result<(PathBuf, SimLang), SimError> {
    let root = std::env::current_exe()
        .map_err(|e| SimError::Io(e.to_string()))?
        .with_file_name(name);
    let result = (|| -> std::io::Result<SimLang> {
        fs::create_dir_all(&root)?;
        match Layout::read(&root)? {
            None => {
                let items = library::builtin_resources();
                let mut layout = Layout::initial(&items);
                layout.language = lang as u8;
                library::save(&root, &items, &layout)?;
                Ok(lang)
            }
            Some(mut layout) if layout.films.len() < library::SLOT_COUNT => {
                let mut items = library::builtin_resources();
                let existing = library::load_catalog(&root, &items)?;
                let previous = layout.films.len();
                layout.extend_films(&items, &existing)?;
                if layout.films.len() == previous {
                    return Ok(SimLang::from_wire(layout.language));
                }
                for lut in existing {
                    if !lut.film && !items.iter().any(|r| r.id == lut.id) {
                        items.push(lut);
                    }
                }
                library::save(&root, &items, &layout)?;
                Ok(SimLang::from_wire(layout.language))
            }
            Some(layout) => Ok(SimLang::from_wire(layout.language)),
        }
    })();
    let language = result.map_err(|e| SimError::Io(e.to_string()))?;
    Ok((root, language))
}

impl SimEngine {
    pub fn mount_card(&mut self, root: &Path) -> Result<(), SimError> {
        let dir = root.join(library::DIRECTORY);
        if !dir.is_dir() {
            return Err(SimError::Io("未找到 PRISM 资源库".into()));
        }
        CARD.set(Some(dir));
        PREVIEW.set(None);
        self.mount()?;
        self.lut_pack_path = Some(root.to_owned());
        Ok(())
    }
    pub fn mount_preview(&mut self, files: HashMap<String, Vec<u8>>) -> Result<(), SimError> {
        CARD.set(None);
        PREVIEW.set(Some(files));
        self.mount()
    }
    fn mount(&mut self) -> Result<(), SimError> {
        // SAFETY: the callbacks are static and no Rust reference is retained by the DLL.
        let status = unsafe { (self.syms.card)(read, write) };
        if status != 0 {
            CARD.set(None);
            return Err(SimError::Initialization(status));
        }
        Ok(())
    }
    pub fn idle(&mut self) {
        unsafe { (self.syms.idle)() }
    }
}
