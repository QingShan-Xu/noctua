import KubaiIcons
import SwiftUI

#if os(macOS)
    import AppKit
#endif

enum NoctuaTheme {
    static func canvas(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: 0x0A0A0B) : Color(hex: 0xFFFFFF)
    }

    static func sidebar(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: 0x101012) : Color(hex: 0xF5F5F7)
    }

    static func inspector(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: 0x101012) : Color(hex: 0xF7F7F9)
    }

    static func surface(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: 0x151518) : Color(hex: 0xF8F8FA)
    }

    static func surfaceElevated(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: 0x1E1E22) : Color(hex: 0xEFEFF2)
    }

    static func activeRow(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color(hex: 0x242429) : Color(hex: 0xE8E8ED)
    }

    static func hoverRow(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color.white.opacity(0.055) : Color.black.opacity(0.04)
    }

    static func hairline(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color.white.opacity(0.085) : Color.black.opacity(0.08)
    }

    static func hairlineStrong(_ scheme: ColorScheme) -> Color {
        scheme == .dark ? Color.white.opacity(0.16) : Color.black.opacity(0.14)
    }

    static let statusGreen = Color(hex: 0x4CD963)
}

struct NoctuaIcon: View {
    let name: KubaiLineName
    var size: CGFloat = 16
    var strokeWidth: Double = 1.7
    var variant: KubaiLineVariant = .outline
    var color: Color = .primary
    var isActive: Bool? = nil
    var label: String? = nil

    var body: some View {
        KubaiLineIcon(
            name,
            isActive: isActive,
            size: size,
            strokeWidth: strokeWidth,
            variant: variant,
            color: color,
            label: label
        )
    }
}

struct NoctuaPrimaryButtonStyle: ButtonStyle {
    @Environment(\.colorScheme) private var scheme
    @Environment(\.isEnabled) private var enabled
    var compact = false

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: compact ? 12 : 13, weight: .semibold))
            .foregroundStyle(scheme == .dark ? Color(hex: 0x0A0A0B) : Color.white)
            .padding(.horizontal, compact ? 12 : 16)
            .frame(height: compact ? 28 : 34)
            .background(
                (scheme == .dark ? Color.white : Color(hex: 0x141416))
                    .opacity(configuration.isPressed ? 0.82 : (enabled ? 1 : 0.4)),
                in: RoundedRectangle(cornerRadius: compact ? 8 : 9)
            )
            .contentShape(RoundedRectangle(cornerRadius: compact ? 8 : 9))
    }
}

struct NoctuaSecondaryButtonStyle: ButtonStyle {
    @Environment(\.colorScheme) private var scheme
    @Environment(\.isEnabled) private var enabled
    var compact = false

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: compact ? 12 : 13, weight: .medium))
            .foregroundStyle(
                (scheme == .dark ? Color.white.opacity(0.92) : Color(hex: 0x1A1A1A))
                    .opacity(enabled ? 1 : 0.45)
            )
            .padding(.horizontal, compact ? 10 : 13)
            .frame(height: compact ? 28 : 34)
            .background(
                (scheme == .dark ? Color(hex: 0x1F1F23) : Color.white)
                    .opacity(configuration.isPressed ? 0.72 : 1),
                in: RoundedRectangle(cornerRadius: compact ? 8 : 9)
            )
            .overlay(
                RoundedRectangle(cornerRadius: compact ? 8 : 9)
                    .strokeBorder(NoctuaTheme.hairlineStrong(scheme), lineWidth: 0.75)
            )
            .contentShape(RoundedRectangle(cornerRadius: compact ? 8 : 9))
    }
}

struct NoctuaCircleIconButtonStyle: ButtonStyle {
    @Environment(\.colorScheme) private var scheme
    var size: CGFloat = 34
    var active = false

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .frame(width: size, height: size)
            .background(
                (active
                    ? (scheme == .dark ? Color.white.opacity(0.18) : Color.black.opacity(0.1))
                    : (scheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.05)))
                    .opacity(configuration.isPressed ? 0.65 : 1),
                in: Circle()
            )
            .overlay(
                Circle()
                    .strokeBorder(
                        active ? NoctuaTheme.hairlineStrong(scheme) : NoctuaTheme.hairline(scheme),
                        lineWidth: 0.75)
            )
            .contentShape(Circle())
    }
}
