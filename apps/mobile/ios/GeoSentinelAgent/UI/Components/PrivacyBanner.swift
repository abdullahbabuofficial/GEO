import SwiftUI

/// Persistent honesty copy: tracking is visible, permission-based, and revocable.
/// Never claim tamper-proof or silent monitoring.
struct PrivacyBanner: View {
    let text: String

    var body: some View {
        Text(text)
            .font(.footnote)
            .foregroundStyle(GeoTheme.deepInk)
            .padding(12)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(GeoTheme.seafoam.opacity(0.18), in: RoundedRectangle(cornerRadius: 12))
            .accessibilityLabel(text)
    }
}
