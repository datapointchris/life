import LifeKit
import SwiftAppKit
import SwiftUI
import UIKit

/// The device-code sign-in: the code shows here while the approval page opens in the browser.
struct SignInView: View {
    @Environment(\.look) private var look
    let session: SessionModel

    var body: some View {
        VStack(spacing: 20) {
            Text("Life")
                .font(look.text(TypeSize.screen * 2, bold: true, relativeTo: .largeTitle))
                .foregroundStyle(Color(look[.accentLight]))
            switch session.state {
            case .waitingForApproval(let prompt):
                Text("Approve this code on the page that opened")
                    .font(look.text(TypeSize.row))
                    .foregroundStyle(Color(look[.text]))
                Text(prompt.userCode)
                    .font(look.text(TypeSize.screen * 1.5, bold: true, relativeTo: .title))
                    .foregroundStyle(Color(look[.accent]))
                    .textSelection(.enabled)
                Button("Open the approval page again") {
                    UIApplication.shared.open(prompt.browserURL)
                }
                .font(look.text(TypeSize.row))
                .frame(minHeight: look.touchTarget)
                ProgressView()
            case .signedOut(let reason):
                if let reason {
                    Text(reason)
                        .font(look.text(TypeSize.row))
                        .foregroundStyle(Color(look[.error]))
                        .multilineTextAlignment(.center)
                }
                Button {
                    session.signIn { url in
                        UIApplication.shared.open(url)
                    }
                } label: {
                    Text("Sign in")
                        .font(look.text(TypeSize.block, bold: true))
                        .foregroundStyle(Color(look[.accent]))
                        .padding(.horizontal, 28)
                        .frame(minHeight: look.touchTarget)
                }
                .buttonStyle(.plain)
                .raised(radius: Radius.pill)
            case .checking, .signedIn:
                ProgressView()
            }
        }
        .padding()
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color(look[.primaryDarker]))
    }
}
