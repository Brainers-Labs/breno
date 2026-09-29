import SwiftUI
import UIKit

// Breno design tokens (DESIGN.md): 70% neutral (Ivory / Deep, Graphite),
// 20% structural green (Forest), 10% accent (Emerald for actions, Mint for
// intelligence indicators).
enum Theme {
    static let canvas = dynamic(light: 0xF7F8F4, dark: 0x071412)
    static let surface = dynamic(light: 0xFFFFFF, dark: 0x0D2924)
    static let surfaceSubtle = dynamic(light: 0xE8EFEB, dark: 0x112F29)
    static let border = dynamic(light: 0xE5EBE7, dark: 0x1D3A34)
    static let textPrimary = dynamic(light: 0x161B19, dark: 0xF7F8F4)
    static let textSecondary = dynamic(light: 0x7C8581, dark: 0x9BA8A3)
    static let action = Color(hex: 0x176B5B)
    static let intelligence = Color(hex: 0x8FD8BF)
    static let forest = Color(hex: 0x0D2924)

    private static func dynamic(light: UInt32, dark: UInt32) -> Color {
        Color(UIColor { $0.userInterfaceStyle == .dark ? UIColor(hex: dark) : UIColor(hex: light) })
    }
}

extension Color {
    init(hex: UInt32) { self.init(uiColor: UIColor(hex: hex)) }
}

extension UIColor {
    convenience init(hex: UInt32) {
        self.init(
            red: CGFloat((hex >> 16) & 0xFF) / 255,
            green: CGFloat((hex >> 8) & 0xFF) / 255,
            blue: CGFloat(hex & 0xFF) / 255,
            alpha: 1)
    }
}

/// A quiet card on the canvas.
struct Card<Content: View>: View {
    @ViewBuilder var content: Content
    var body: some View {
        VStack(alignment: .leading, spacing: 10) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(16)
            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 18, style: .continuous).stroke(Theme.border))
    }
}

struct PrimaryButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.body.weight(.semibold))
            .frame(maxWidth: .infinity, minHeight: 48)
            .foregroundStyle(.white)
            .background(Theme.action.opacity(configuration.isPressed ? 0.8 : 1), in: Capsule())
    }
}

/// Loading / empty / error states — never placeholder data.
struct StatusView: View {
    enum Kind { case loading, empty(String, String), error(String) }
    let kind: Kind
    var retry: (() -> Void)?

    var body: some View {
        VStack(spacing: 10) {
            switch kind {
            case .loading:
                ProgressView()
            case .empty(let title, let detail):
                Text(title).font(.headline).foregroundStyle(Theme.textPrimary)
                Text(detail).font(.subheadline).foregroundStyle(Theme.textSecondary).multilineTextAlignment(.center)
            case .error(let message):
                Image(systemName: "exclamationmark.triangle").foregroundStyle(Theme.textSecondary)
                Text(message).font(.subheadline).foregroundStyle(Theme.textSecondary).multilineTextAlignment(.center)
                if let retry { Button("Try again", action: retry).tint(Theme.action) }
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 32)
    }
}
