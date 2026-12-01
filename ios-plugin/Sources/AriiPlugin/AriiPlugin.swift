import Arii
import Capacitor
import Foundation
import UIKit

@objc(AriiPlugin)
public class AriiPlugin: CAPPlugin, CAPBridgedPlugin {
    public let identifier = "AriiPlugin"
    public let jsName = "Arii"
    public let pluginMethods: [CAPPluginMethod] = [
        CAPPluginMethod(name: "call", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "copyText", returnType: CAPPluginReturnPromise),
        CAPPluginMethod(name: "haptic", returnType: CAPPluginReturnPromise),
    ]

    // Leave has to run while a Join is still blocked.
    private let calls = DispatchQueue(label: "app.arii.calls", qos: .userInitiated, attributes: .concurrent)
    private var startError: String?
    private var sink: EventForwarder?

    override public func load() {
        let fm = FileManager.default
        let dir = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("arii", isDirectory: true)
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)

        let forwarder = EventForwarder(plugin: self)
        sink = forwarder
        var err: NSError?
        if !MobileStart(dir.path, forwarder, &err) {
            startError = err?.localizedDescription ?? "unknown error"
        }

        // A link that launched the app arrives before the observer is added.
        if let url = ApplicationDelegateProxy.shared.lastURL {
            MobileOpenLink(url.absoluteString)
        }

        let nc = NotificationCenter.default
        nc.addObserver(self, selector: #selector(didOpenURL(_:)), name: .capacitorOpenURL, object: nil)
        nc.addObserver(self, selector: #selector(didEnterBackground), name: UIApplication.didEnterBackgroundNotification, object: nil)
        nc.addObserver(self, selector: #selector(willEnterForeground), name: UIApplication.willEnterForegroundNotification, object: nil)
        nc.addObserver(self, selector: #selector(willTerminate), name: UIApplication.willTerminateNotification, object: nil)
    }

    @objc func call(_ call: CAPPluginCall) {
        let method = call.getString("method") ?? ""
        let args = call.getString("args") ?? "[]"
        if let startError {
            call.reject("arii failed to start: \(startError)")
            return
        }
        calls.async {
            var err: NSError?
            let result = MobileCall(method, args, &err)
            if let err {
                call.reject(err.localizedDescription)
            } else {
                call.resolve(["result": result])
            }
        }
    }

    @objc func copyText(_ call: CAPPluginCall) {
        let text = call.getString("text") ?? ""
        DispatchQueue.main.async {
            UIPasteboard.general.string = text
            call.resolve()
        }
    }

    @objc func haptic(_ call: CAPPluginCall) {
        DispatchQueue.main.async {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            call.resolve()
        }
    }

    @objc private func didOpenURL(_ notification: Notification) {
        guard let info = notification.object as? [String: Any?], let url = info["url"] as? URL else { return }
        MobileOpenLink(url.absoluteString)
    }

    @objc private func didEnterBackground() { MobilePause() }
    @objc private func willEnterForeground() { MobileResume() }
    @objc private func willTerminate() { MobileStop() }

    fileprivate func emit(_ name: String, _ data: String) {
        notifyListeners("event", data: ["name": name, "data": data])
    }
}

private final class EventForwarder: NSObject, MobileEventSinkProtocol {
    private weak var plugin: AriiPlugin?

    init(plugin: AriiPlugin) {
        self.plugin = plugin
    }

    func onEvent(_ name: String?, data: String?) {
        plugin?.emit(name ?? "", data ?? "")
    }
}
