// Keys taken from the whole system, by Carbon's RegisterEventHotKey: it needs no permission and tells of nothing but
// the key itself, which the app in front then does not get. All of it runs on the main thread.
use objc2::rc::Retained;
use objc2_foundation::{NSArray, NSDictionary, NSNumber, NSString, ns_string};
use std::cell::RefCell;
use std::ffi::c_void;
use std::ptr::null_mut;
use std::rc::Rc;

type Ref = *mut c_void;

#[repr(C)]
#[derive(Clone, Copy)]
struct HotKeyId {
    signature: u32,
    id: u32,
}
#[repr(C)]
struct EventType {
    class: u32,
    kind: u32,
}

#[link(name = "Carbon", kind = "framework")]
unsafe extern "C" {
    fn GetApplicationEventTarget() -> Ref;
    fn InstallEventHandler(
        target: Ref,
        handler: extern "C" fn(Ref, Ref, *mut c_void) -> i32,
        n: usize,
        kinds: *const EventType,
        user: *mut c_void,
        out: *mut Ref,
    ) -> i32;
    fn GetEventParameter(
        event: Ref,
        name: u32,
        kind: u32,
        actual_kind: *mut u32,
        size: usize,
        actual_size: *mut usize,
        out: *mut c_void,
    ) -> i32;
    fn RegisterEventHotKey(
        key: u32,
        modifiers: u32,
        id: HotKeyId,
        target: Ref,
        options: u32,
        out: *mut Ref,
    ) -> i32;
    fn UnregisterEventHotKey(key: Ref) -> i32;
    fn GetEventKind(event: Ref) -> u32;
    fn CopySymbolicHotKeys(out: *mut *mut NSArray<NSDictionary<NSString, NSNumber>>) -> i32;
}

pub const COMMAND: u32 = 0x100;
pub const SHIFT: u32 = 0x200;
pub const OPTION: u32 = 0x800;
pub const CONTROL: u32 = 0x1000;

const SIGNATURE: u32 = u32::from_be_bytes(*b"smth");

const PRESSED: u32 = 5;
const RELEASED: u32 = 6;

type Heard = Rc<dyn Fn(bool)>;
thread_local! {
    // By the number a key was taken with; None until the first one is.
    static HEARD: RefCell<Option<Vec<Heard>>> = const { RefCell::new(None) };
}

// HotKey is a key that is taken for as long as this lives.
pub struct HotKey(Ref);

impl Drop for HotKey {
    fn drop(&mut self) {
        unsafe { UnregisterEventHotKey(self.0) };
    }
}

// Does is what a key does, to take keys with.
#[derive(Clone, Copy)]
pub struct Does(u32);

// does keeps f for the keys it is given to (take). It is for once in the life of the app.
pub fn does(f: impl Fn() + 'static) -> Does {
    does_both(move |down| {
        if down {
            f();
        }
    })
}

// does_both is that with the key let go too: f hears whether it is down.
pub fn does_both(f: impl Fn(bool) + 'static) -> Does {
    HEARD.with_borrow_mut(|h| {
        let l = h.get_or_insert_with(|| {
            let kinds = [PRESSED, RELEASED].map(|kind| EventType {
                class: u32::from_be_bytes(*b"keyb"),
                kind,
            });
            unsafe {
                InstallEventHandler(
                    GetApplicationEventTarget(),
                    on_key,
                    kinds.len(),
                    kinds.as_ptr(),
                    null_mut(),
                    null_mut(),
                );
            }
            vec![]
        });
        l.push(Rc::new(f));
        Does(l.len() as u32)
    })
}

// take takes the key with this code; None when the system does not give it.
pub fn take(key: u32, modifiers: u32, does: Does) -> Option<HotKey> {
    let id = HotKeyId {
        signature: SIGNATURE,
        id: does.0,
    };
    let mut out = null_mut();
    let e = unsafe {
        RegisterEventHotKey(key, modifiers, id, GetApplicationEventTarget(), 0, &mut out)
    };
    (e == 0).then_some(HotKey(out))
}

extern "C" fn on_key(_: Ref, event: Ref, _: *mut c_void) -> i32 {
    const NOT_OURS: i32 = -9874; // eventNotHandledErr
    let mut id = HotKeyId {
        signature: 0,
        id: 0,
    };
    let e = unsafe {
        GetEventParameter(
            event,
            u32::from_be_bytes(*b"----"),
            u32::from_be_bytes(*b"hkid"),
            null_mut(),
            size_of::<HotKeyId>(),
            null_mut(),
            (&raw mut id).cast(),
        )
    };
    if e != 0 || id.signature != SIGNATURE {
        return NOT_OURS;
    }
    // Not held while it runs: it may take or leave keys.
    let f = HEARD.with_borrow(|h| {
        let i = (id.id as usize).checked_sub(1)?;
        h.as_ref()?.get(i).cloned()
    });
    match f {
        Some(f) => {
            f(unsafe { GetEventKind(event) } == PRESSED);
            0
        }
        None => NOT_OURS,
    }
}

// system is the shortcuts macOS has on for itself: the key, and its modifiers as above.
pub fn system() -> Vec<(u16, u32)> {
    const FN: i64 = 0x2_0000; // those with Fn are other keys to the person
    let mut out = null_mut();
    unsafe { CopySymbolicHotKeys(&mut out) };
    let Some(all) = (unsafe { Retained::from_raw(out) }) else {
        return vec![];
    };
    let of = |d: &NSDictionary<NSString, NSNumber>, k: &NSString| {
        d.objectForKey(k).map_or(0, |n| n.as_i64())
    };
    all.iter()
        .filter(|d| of(d, ns_string!("kHISymbolicHotKeyEnabled")) != 0)
        .filter_map(|d| {
            let mods = of(&d, ns_string!("kHISymbolicHotKeyModifiers"));
            let code = of(&d, ns_string!("kHISymbolicHotKeyCode"))
                .try_into()
                .ok()?;
            (mods & FN == 0).then_some((code, mods as u32 & 0x1f00))
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn macos_tells_its_own_and_gives_the_rest() {
        assert!(
            system().iter().any(|k| k.0 == 49 && k.1 & COMMAND != 0),
            "Spotlight is not in it"
        );
    }
}
