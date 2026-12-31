// macOS notifications through UNUserNotificationCenter. The notification plugin's macOS path uses
// NSUserNotificationCenter, which current macOS no longer shows. The delegate shows a banner even
// while smithy is the front app, and a click hands back the notice it was about. Needs the bundled app (a bundle id); never called in tests.
use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::{Bool, NSObject, NSObjectProtocol, ProtocolObject};
use objc2::{AnyThread, define_class, msg_send};
use objc2_foundation::{NSArray, NSError, NSString};
use objc2_user_notifications::{
    UNAuthorizationOptions, UNMutableNotificationContent, UNNotification,
    UNNotificationPresentationOptions, UNNotificationRequest, UNNotificationResponse,
    UNUserNotificationCenter, UNUserNotificationCenterDelegate,
};
use std::collections::BTreeMap;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Mutex, OnceLock};

define_class!(
    #[unsafe(super(NSObject))]
    #[name = "SmithyNotifyDelegate"]
    struct Delegate;

    unsafe impl NSObjectProtocol for Delegate {}

    unsafe impl UNUserNotificationCenterDelegate for Delegate {
        #[unsafe(method(userNotificationCenter:willPresentNotification:withCompletionHandler:))]
        fn will_present(
            &self,
            _center: &UNUserNotificationCenter,
            _n: &UNNotification,
            done: &block2::DynBlock<dyn Fn(UNNotificationPresentationOptions)>,
        ) {
            done.call((UNNotificationPresentationOptions::Banner
                | UNNotificationPresentationOptions::List
                | UNNotificationPresentationOptions::Sound,));
        }

        #[unsafe(method(userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:))]
        fn did_receive(
            &self,
            _center: &UNUserNotificationCenter,
            r: &UNNotificationResponse,
            done: &block2::DynBlock<dyn Fn()>,
        ) {
            if let Some(f) = CLICK.get() {
                f(crate::watch::tagged(
                    &r.notification().request().identifier().to_string(),
                ));
            }
            done.call(());
        }
    }
);

static CLICK: OnceLock<Box<dyn Fn(i64) + Send + Sync>> = OnceLock::new();

// init asks for permission once (macOS remembers the answer) and sets the delegate; click gets the
// notice a clicked notification was about (0: none).
pub fn init(click: impl Fn(i64) + Send + Sync + 'static) {
    let _ = CLICK.set(Box::new(click));
    let center = UNUserNotificationCenter::currentNotificationCenter();
    let this = Delegate::alloc().set_ivars(());
    let d: Retained<Delegate> = unsafe { msg_send![super(this), init] };
    center.setDelegate(Some(ProtocolObject::from_ref(&*d)));
    // The center keeps its delegate weakly: this one lives as long as the app.
    std::mem::forget(d);
    let done = RcBlock::new(|_ok: Bool, _err: *mut NSError| {});
    center.requestAuthorizationWithOptions_completionHandler(
        UNAuthorizationOptions::Alert | UNAuthorizationOptions::Sound,
        &done,
    );
}

static NEXT: AtomicU64 = AtomicU64::new(1);

// LAST is the identifier of the notification on screen about each thing.
static LAST: Mutex<BTreeMap<String, String>> = Mutex::new(BTreeMap::new());

pub fn show(title: &str, body: &str, notice: i64, about: &str) {
    let content = UNMutableNotificationContent::new();
    content.setTitle(&NSString::from_str(title));
    content.setBody(&NSString::from_str(body));
    let tag = crate::watch::tag(NEXT.fetch_add(1, Ordering::Relaxed), notice);
    let id = NSString::from_str(&tag);
    let req = UNNotificationRequest::requestWithIdentifier_content_trigger(&id, &content, None);
    let center = UNUserNotificationCenter::currentNotificationCenter();
    if !about.is_empty() {
        let old = LAST.lock().unwrap().insert(about.to_string(), tag);
        if let Some(old) = old {
            center.removeDeliveredNotificationsWithIdentifiers(&NSArray::from_retained_slice(&[
                NSString::from_str(&old),
            ]));
        }
    }
    center.addNotificationRequest_withCompletionHandler(&req, None);
}
