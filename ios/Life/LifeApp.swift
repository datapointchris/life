import LifeKit
import SwiftAppKit
import SwiftUI

@main
struct LifeApp: App {
    @State private var screens: LifeScreens

    init() {
        LookFonts.register(.webApp)
        screens = LifeScreens(connection: .onThisPhone(api: Self.api, product: LifeScreens.product))
    }

    /// The API's address, which `LIFE_API_URL` in `project.yml` writes into the Info.plist as `LifeAPIURL`.
    private static var api: URL {
        guard let text = Bundle.main.object(forInfoDictionaryKey: "LifeAPIURL") as? String, let url = URL(string: text) else {
            preconditionFailure("The Info.plist names no LifeAPIURL, so the app has no API to call")
        }
        return url
    }

    var body: some Scene {
        WindowGroup {
            RootView(screens: screens)
        }
    }
}
