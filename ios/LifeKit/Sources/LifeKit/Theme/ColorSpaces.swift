import Foundation

/// A color ready for the screen: gamma-encoded components in 0...1, in the space they were computed for.
public struct ScreenColor: Sendable, Hashable {
    public enum Space: Sendable, Hashable {
        /// A `#rrggbb` from a named theme.
        case sRGB
        /// An OKLCH formula, which Safari on an iPhone draws in Display P3, so the app does too.
        case displayP3
    }

    public let space: Space
    public let red: Double
    public let green: Double
    public let blue: Double
    public let opacity: Double

    public init(space: Space, red: Double, green: Double, blue: Double, opacity: Double = 1) {
        self.space = space
        self.red = red
        self.green = green
        self.blue = blue
        self.opacity = opacity
    }

    /// A `#rrggbb` color, or nil where the text is not one.
    public init?(hex: String) {
        let digits = hex.hasPrefix("#") ? hex.dropFirst() : Substring(hex)
        guard digits.count == 6, let value = UInt32(digits, radix: 16) else {
            return nil
        }
        self.init(
            space: .sRGB,
            red: Double((value >> 16) & 0xFF) / 255,
            green: Double((value >> 8) & 0xFF) / 255,
            blue: Double(value & 0xFF) / 255
        )
    }
}

// The matrices are Björn Ottosson's OKLab definition and the sRGB to Display P3 conversion, as CSS Color 4 gives them.
extension OKLCH {
    /// The color in Display P3, clipped per channel where it falls outside, as a browser draws an out-of-gamut oklch().
    public func displayP3(opacity: Double = 1) -> ScreenColor {
        let (r, g, b) = linearSRGB()
        let p3 = (
            0.822_462_1 * r + 0.177_538_0 * g,
            0.033_194_1 * r + 0.966_805_8 * g,
            0.017_082_7 * r + 0.072_397_4 * g + 0.910_519_9 * b
        )
        return ScreenColor(
            space: .displayP3, red: encode(p3.0), green: encode(p3.1), blue: encode(p3.2), opacity: opacity)
    }

    func linearSRGB() -> (Double, Double, Double) {
        let radians = hue * .pi / 180
        let a = chroma * cos(radians)
        let b = chroma * sin(radians)
        let l = pow(lightness + 0.396_337_777_4 * a + 0.215_803_757_3 * b, 3)
        let m = pow(lightness - 0.105_561_345_8 * a - 0.063_854_172_8 * b, 3)
        let s = pow(lightness - 0.089_484_177_5 * a - 1.291_485_548_0 * b, 3)
        return (
            4.076_741_662_1 * l - 3.307_711_591_3 * m + 0.230_969_929_2 * s,
            -1.268_438_004_6 * l + 2.609_757_401_1 * m - 0.341_319_396_5 * s,
            -0.004_196_086_3 * l - 0.703_418_614_7 * m + 1.707_614_701_0 * s
        )
    }

    /// The OKLCH of an sRGB color, as CSS relative color syntax reads `oklch(from #rrggbb l c h)`.
    public init(sRGB color: ScreenColor) {
        let r = decode(color.red)
        let g = decode(color.green)
        let b = decode(color.blue)
        let l = cbrt(0.412_221_470_8 * r + 0.536_332_536_3 * g + 0.051_445_992_9 * b)
        let m = cbrt(0.211_903_498_2 * r + 0.680_699_545_1 * g + 0.107_396_956_6 * b)
        let s = cbrt(0.088_302_461_9 * r + 0.281_718_837_6 * g + 0.629_978_700_5 * b)
        let lightness = 0.210_454_255_3 * l + 0.793_617_785_0 * m - 0.004_072_046_8 * s
        let a = 1.977_998_495_1 * l - 2.428_592_205_0 * m + 0.450_593_709_9 * s
        let bAxis = 0.025_904_037_1 * l + 0.782_771_766_2 * m - 0.808_675_766_0 * s
        let hue = atan2(bAxis, a) * 180 / .pi
        self.init(lightness: lightness, chroma: (a * a + bAxis * bAxis).squareRoot(), hue: hue < 0 ? hue + 360 : hue)
    }
}

/// The sRGB transfer function, which Display P3 shares.
private func encode(_ linear: Double) -> Double {
    let clipped = min(max(linear, 0), 1)
    return clipped <= 0.003_130_8 ? 12.92 * clipped : 1.055 * pow(clipped, 1 / 2.4) - 0.055
}

private func decode(_ encoded: Double) -> Double {
    encoded <= 0.040_45 ? encoded / 12.92 : pow((encoded + 0.055) / 1.055, 2.4)
}
