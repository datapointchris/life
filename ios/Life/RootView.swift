import LifeKit
import SwiftUI

/// The sign-in while signed out, and the two tabs once signed in, all drawn in the person's look.
struct RootView: View {
    @Environment(\.scenePhase) private var scenePhase
    let screens: LifeScreens

    var body: some View {
        let look = screens.appearance.look
        Group {
            switch screens.session.state {
            case .signedIn:
                LifeTabs(screens: screens)
            case .signedOut, .waitingForApproval:
                SignInView(session: screens.session)
            case .checking:
                ProgressView()
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Color(look[.primaryDarker]))
            }
        }
        .environment(\.look, look)
        .font(look.text(TypeSize.row))
        .tint(Color(look[.accent]))
        .preferredColorScheme(look.isDark ? .dark : .light)
        .task { [screens] in await screens.session.check() }
        .task(id: screens.session.state) { [screens] in
            if case .signedIn = screens.session.state {
                await screens.refresh()
            }
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active, case .signedIn = screens.session.state {
                Task { await screens.refresh() }
            }
        }
        // Today's blocks belong to one day, so a screen left open past midnight reads the new one.
        .onReceive(NotificationCenter.default.publisher(for: .NSCalendarDayChanged)) { _ in
            if case .signedIn = screens.session.state {
                Task { await screens.refresh() }
            }
        }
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
