// Keys taken from the whole system, by Carbon's RegisterEventHotKey: it needs no permission and tells of nothing but
// the key itself, which the app in front then does not get. All of it runs on the main thread.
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
}

pub const COMMAND: u32 = 0x100;
pub const SHIFT: u32 = 0x200;
pub const OPTION: u32 = 0x800;
pub const CONTROL: u32 = 0x1000;

const SIGNATURE: u32 = u32::from_be_bytes(*b"smth");

type Heard = Rc<dyn Fn()>;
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
    HEARD.with_borrow_mut(|h| {
        let l = h.get_or_insert_with(|| {
            let pressed = EventType {
                class: u32::from_be_bytes(*b"keyb"),
                kind: 5,
            };
            unsafe {
                InstallEventHandler(
                    GetApplicationEventTarget(),
                    on_key,
                    1,
                    &pressed,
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
            f();
            0
        }
        None => NOT_OURS,
    }
}
