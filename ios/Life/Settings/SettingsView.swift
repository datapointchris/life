import LifeKit
import SwiftAppKit
import SwiftUI

/// What `life auth status` prints, and the sign-out that `life auth logout` does.
struct SettingsView: View {
    @Environment(\.dismiss) private var dismiss
    let session: SessionModel

    var body: some View {
        NavigationStack {
            List {
                Section("Sign-in") {
                    LabeledContent("API", value: session.api.absoluteString)
                    LabeledContent("Issuer", value: session.issuer?.absoluteString ?? "—")
                    LabeledContent("Client id", value: session.clientID)
                    LabeledContent("State", value: state)
                }
                Section {
                    Button("Sign out", role: .destructive) {
                        Task {
                            await session.signOut()
                            dismiss()
                        }
                    }
                }
            }
            .textSelection(.enabled)
            .navigationTitle("Settings")
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                }
            }
        }
    }

    private var state: String {
        switch session.state {
        case .checking: "Checking"
        case .signedOut: "Signed out"
        case .waitingForApproval: "Waiting for approval"
        case .signedIn: "Signed in"
        }
    }
}
