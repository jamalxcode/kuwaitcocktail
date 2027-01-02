// Makes the app icon and the logo from cocktail.webp:
//   swift assets/logo/make.swift   (from the top of the repository)
// The picture is cut to the rounded square that macOS uses for apps, just inside its own edge.
import AppKit
import SwiftUI
import UniformTypeIdentifiers

let art = NSImage(contentsOfFile: "assets/logo/cocktail.webp")!.cgImage(forProposedRect: nil, context: nil, hints: nil)!
let tile = art.cropping(to: CGRect(x: 134, y: 120, width: 976, height: 976))!
let space = CGColorSpace(name: CGColorSpace.sRGB)!

// A square picture of size px, with the tile taking up part of it.
func draw(_ px: Int, part: CGFloat, shadow: Bool) -> CGImage {
  let c = CGContext(data: nil, width: px, height: px, bitsPerComponent: 8, bytesPerRow: 0, space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
  let s = CGFloat(px), w = s * part, r = CGRect(x: (s - w) / 2, y: (s - w) / 2, width: w, height: w)
  let shape = Path(roundedRect: r, cornerRadius: w * 0.225, style: .continuous).cgPath
  c.interpolationQuality = .high
  if shadow {
    c.saveGState()
    c.setShadow(offset: CGSize(width: 0, height: -s * 0.01), blur: s * 0.022, color: CGColor(gray: 0, alpha: 0.35))
    c.addPath(shape); c.setFillColor(CGColor(srgbRed: 0.45, green: 0.93, blue: 0.87, alpha: 1)); c.fillPath()
    c.restoreGState()
  }
  c.addPath(shape); c.clip()
  c.draw(tile, in: r)
  if px >= 64 { // the lit edge of the original
    c.addPath(shape); c.setStrokeColor(CGColor(srgbRed: 0.85, green: 1, blue: 0.97, alpha: 0.55)); c.setLineWidth(w * 0.008); c.strokePath()
  }
  return c.makeImage()!
}
func png(_ i: CGImage) -> Data { NSBitmapImageRep(cgImage: i).representation(using: .png, properties: [:])! }

// macOS: 824 of 1024 points, with room for the shadow
let set = FileManager.default.temporaryDirectory.appendingPathComponent("kuwaitcocktail-\(UUID().uuidString).iconset")
try FileManager.default.createDirectory(at: set, withIntermediateDirectories: true)
for n in [16, 32, 128, 256, 512] {
  for k in [1, 2] { try png(draw(n * k, part: 0.8047, shadow: true)).write(to: set.appendingPathComponent("icon_\(n)x\(n)\(k == 2 ? "@2x" : "").png")) }
}
let p = Process()
p.executableURL = URL(fileURLWithPath: "/usr/bin/iconutil")
p.arguments = ["-c", "icns", set.path, "-o", "assets/Kuwait-Cocktail.icns"]
try p.run(); p.waitUntilExit()
try FileManager.default.removeItem(at: set)
guard p.terminationStatus == 0 else { fatalError("iconutil failed") }

// inside the browser and in the README
try png(draw(256, part: 0.9, shadow: true)).write(to: URL(fileURLWithPath: "internal/ui/icon.png"))

// Windows: one file with PNG pictures
func le<T: FixedWidthInteger>(_ v: T) -> Data { withUnsafeBytes(of: v.littleEndian) { Data($0) } }
let sizes = [16, 20, 24, 32, 40, 48, 64, 96, 128, 256], pics = sizes.map { png(draw($0, part: 0.99, shadow: false)) }
var ico = le(UInt16(0)) + le(UInt16(1)) + le(UInt16(sizes.count)), at = 6 + 16 * sizes.count
for (n, d) in zip(sizes, pics) {
  ico += Data([UInt8(n % 256), UInt8(n % 256), 0, 0]) + le(UInt16(1)) + le(UInt16(32)) + le(UInt32(d.count)) + le(UInt32(at))
  at += d.count
}
for d in pics { ico += d }
try ico.write(to: URL(fileURLWithPath: "assets/Kuwait-Cocktail.ico"))
