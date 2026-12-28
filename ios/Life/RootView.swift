import LifeKit
import SwiftAppKit
import SwiftUI

/// The sign-in while signed out, and the two tabs once signed in, all drawn in the person's look. The gate reads
/// both tabs again when the app comes to the front, and when the day turns.
struct RootView: View {
    let screens: LifeScreens

    var body: some View {
        let look = screens.appearance.look
        SignInGate(session: screens.session, refresh: { [screens] in await screens.refresh() }) {
            ProgressView()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .background(Color(look[.primaryDarker]))
        } signIn: {
            SignInView(session: screens.session)
        } signedIn: {
            LifeTabs(screens: screens)
        }
        .environment(\.look, look)
        .font(look.text(TypeSize.row))
        .tint(Color(look[.accent]))
        .preferredColorScheme(look.isDark ? .dark : .light)
    }
}

enum LifeTab: Hashable {
    case today
    case shopping
}

struct LifeTabs: View {
    @Environment(\.look) private var look
    let screens: LifeScreens
    @State private var tab = LifeTab.today
    @State private var showingSettings = false

    var body: some View {
        TabView(selection: $tab) {
            Tab("Today", systemImage: "sun.max", value: LifeTab.today) {
                TodayView(screens: screens, showShopping: { tab = .shopping }, showSettings: { showingSettings = true })
            }
            Tab("Shopping", systemImage: "cart", value: LifeTab.shopping) {
                ShoppingView(model: screens.shopping, undo: screens.undo, zone: screens.appearance.calendar.zone)
            }
        }
        .toolbarBackground(Color(look[.primary]), for: .tabBar)
        .toolbarBackground(.visible, for: .tabBar)
        .sheet(isPresented: $showingSettings) {
            SettingsView(session: screens.session)
        }
    }
}
