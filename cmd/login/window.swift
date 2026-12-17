// A window showing start.gg's login page. Whenever start.gg's cookies change it
// prints them, with the browser's user agent, as one line of JSON. It is run by
// `octagon login`, which stops it once the cookies work.
import AppKit
import WebKit

final class LoginWindow: NSObject, NSApplicationDelegate, NSWindowDelegate {
    var window: NSWindow!
    var web: WKWebView!
    var reported = ""

    func applicationDidFinishLaunching(_ notification: Notification) {
        addEditMenu()

        let config = WKWebViewConfiguration()
        // Start logged out, and keep nothing on disk.
        config.websiteDataStore = .nonPersistent()
        web = WKWebView(frame: NSRect(x: 0, y: 0, width: 520, height: 760), configuration: config)

        window = NSWindow(
            contentRect: web.frame,
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered, defer: false)
        window.title = "Log in to start.gg for Octagon"
        window.contentView = web
        window.delegate = self
        window.center()
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)

        web.load(URLRequest(url: URL(string: "https://www.start.gg/login")!))
        Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { _ in self.report() }
    }

    func report() {
        web.configuration.websiteDataStore.httpCookieStore.getAllCookies { cookies in
            let cookie = cookies
                .filter { $0.domain.hasSuffix("start.gg") }
                .map { "\($0.name)=\($0.value)" }
                .sorted()
                .joined(separator: "; ")
            if cookie.isEmpty || cookie == self.reported { return }
            self.reported = cookie
            self.web.evaluateJavaScript("navigator.userAgent") { agent, _ in
                let line = ["cookie": cookie, "userAgent": agent as? String ?? ""]
                if let data = try? JSONSerialization.data(withJSONObject: line),
                   let text = String(data: data, encoding: .utf8) {
                    print(text)
                    fflush(stdout)
                }
            }
        }
    }

    // Without an Edit menu, Cmd+V and the other editing shortcuts do nothing.
    func addEditMenu() {
        let edit = NSMenu(title: "Edit")
        edit.addItem(withTitle: "Undo", action: Selector(("undo:")), keyEquivalent: "z")
        edit.addItem(withTitle: "Redo", action: Selector(("redo:")), keyEquivalent: "Z")
        edit.addItem(.separator())
        edit.addItem(withTitle: "Cut", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: "Select All", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        let app = NSMenu(title: "Octagon")
        app.addItem(withTitle: "Quit", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")

        let menu = NSMenu()
        for submenu in [app, edit] {
            let item = NSMenuItem()
            item.submenu = submenu
            menu.addItem(item)
        }
        NSApp.mainMenu = menu
    }

    func windowWillClose(_ notification: Notification) {
        NSApp.terminate(nil)
    }
}

let app = NSApplication.shared
let delegate = LoginWindow()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
