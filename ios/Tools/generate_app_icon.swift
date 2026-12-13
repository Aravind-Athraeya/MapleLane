#!/usr/bin/env swift

// Draws the Maple Lane app icon: a maple leaf cut from a course of
// maple-amber bricks, on asphalt.
//
// The silhouette follows the Canadian Gold Maple Leaf coin — tall central
// lobe, two upper lobes reaching up and out, two lower lobes, long stem.
// Every vertex is rounded slightly, which keeps the points from thinning to
// nothing at home-screen size without softening the leaf into a blob.
//
// Run from the ios/ directory:
//     swift Tools/generate_app_icon.swift
//
// Writes Sources/Resources/Assets.xcassets/AppIcon.appiconset/AppIcon-1024.png
//
// CoreGraphics rather than a design tool so the icon is reproducible, diffable
// as code, and tweakable without leaving the repo.

import AppKit
import CoreGraphics
import Foundation
import ImageIO
import UniformTypeIdentifiers

let size = 1024

// MARK: - Palette (matches Sources/DesignSystem/Theme.swift)

let asphalt = CGColor(red: 0.082, green: 0.090, blue: 0.102, alpha: 1)
let brickHue: CGFloat = 28.0 / 360.0

/// Slight per-brick variation so the course reads as masonry rather than a grid.
///
/// Centred on the Theme's maple brick, #D4832F, which is hue 28, saturation
/// 0.78, brightness 0.83 — not the muddy brown you get by guessing low.
func brickColour(seed: Int) -> CGColor {
    let noise = abs(sin(Double(seed) * 12.9898) * 43758.5453).truncatingRemainder(dividingBy: 1)
    let brightness = 0.82 + (noise - 0.5) * 0.14
    let saturation = 0.76 + (noise - 0.5) * 0.14
    return NSColor(
        hue: brickHue + CGFloat(noise - 0.5) * 0.014,
        saturation: CGFloat(saturation),
        brightness: CGFloat(brightness),
        alpha: 1
    ).cgColor
}

// MARK: - The leaf

/// A maple leaf, in the sports-crest register: broad lobes, shallow notches,
/// every vertex rounded off.
///
/// The compromise between a botanical maple leaf and a card club. The maple
/// silhouette is kept, because the app is called Maple Lane, but the thin
/// spikes that vanish at 60 points are gone: the notches stop well short of the
/// centre so each lobe keeps its mass, and rounding the corners gives the leaf
/// the solidity a clover has.
///
/// Listed as the right half from the top of the central lobe down to the stem,
/// in a 100 x 100 box. The left half is mirrored, so the leaf is symmetrical by
/// construction.
let halfLeaf: [(CGFloat, CGFloat)] = [
    (50,  3),   // tip of the central lobe
    (55, 21),
    (67, 18),   // serration on the central lobe's shoulder
    (63, 32),   // notch
    (87, 26),   // upper side lobe, reaching up and out
    (81, 43),   // notch
    (97, 50),   // the widest point
    (77, 59),   // notch
    (83, 72),   // lower lobe, angling down and out
    (59, 67),   // notch into the stem
    (56, 76),
    (54, 95),   // stem: long and narrow, as on the coin
    (50, 96)
]

/// Builds a closed polygon with every corner rounded to `radius`.
///
/// CoreGraphics clamps the radius per corner when an edge is too short to take
/// it, so the sharp leaf tips round off more than the shallow notches do —
/// which is the effect wanted here.
func roundedPolygon(_ points: [CGPoint], radius: CGFloat) -> CGPath {
    let path = CGMutablePath()
    guard points.count > 2 else { return path }

    // Start mid-edge rather than on a vertex, so the first corner gets rounded
    // like every other one.
    let last = points[points.count - 1]
    path.move(to: CGPoint(x: (last.x + points[0].x) / 2, y: (last.y + points[0].y) / 2))

    for index in points.indices {
        path.addArc(
            tangent1End: points[index],
            tangent2End: points[(index + 1) % points.count],
            radius: radius
        )
    }
    path.closeSubpath()
    return path
}

func mapleLeafPath(in rect: CGRect) -> CGPath {
    let scale = min(rect.width, rect.height) / 100
    let originX = rect.midX - 50 * scale

    func point(_ x: CGFloat, _ y: CGFloat) -> CGPoint {
        // Flip y: the table above reads top-down, CoreGraphics is bottom-up.
        CGPoint(x: originX + x * scale, y: rect.minY + (100 - y) * scale)
    }

    let right = halfLeaf.map { point($0.0, $0.1) }
    let left = halfLeaf.dropLast().reversed().map { point(100 - $0.0, $0.1) }

    return roundedPolygon(right + left, radius: scale * 1.3)
}

// MARK: - Draw

guard let context = CGContext(
    data: nil, width: size, height: size,
    bitsPerComponent: 8, bytesPerRow: 0,
    space: CGColorSpaceCreateDeviceRGB(),
    bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
) else {
    FileHandle.standardError.write(Data("could not create bitmap context\n".utf8))
    exit(1)
}

let canvas = CGRect(x: 0, y: 0, width: size, height: size)

// Asphalt ground.
context.setFillColor(asphalt)
context.fill(canvas)

// A faint warm glow behind the leaf, so the icon is not flat black at the edges.
if let glow = CGGradient(
    colorsSpace: CGColorSpaceCreateDeviceRGB(),
    colors: [
        NSColor(hue: brickHue, saturation: 0.55, brightness: 0.30, alpha: 0.55).cgColor,
        NSColor(hue: brickHue, saturation: 0.55, brightness: 0.18, alpha: 0.0).cgColor
    ] as CFArray,
    locations: [0, 1]
) {
    context.drawRadialGradient(
        glow,
        startCenter: CGPoint(x: canvas.midX, y: canvas.midY * 1.05), startRadius: 0,
        endCenter: CGPoint(x: canvas.midX, y: canvas.midY * 1.05), endRadius: CGFloat(size) * 0.52,
        options: []
    )
}

// The leaf, inset so it breathes inside the rounded mask iOS applies.
let leafRect = canvas.insetBy(dx: CGFloat(size) * 0.085, dy: CGFloat(size) * 0.075)
let leaf = mapleLeafPath(in: leafRect)

context.saveGState()
context.addPath(leaf)
context.clip()

// Brick bond inside the leaf. Deliberately few, large courses: a fine grid
// turns to mush at 60 points on a home screen.
let rows = 8
let columns: CGFloat = 4.6
let rowHeight = leafRect.height / CGFloat(rows)
let brickWidth = leafRect.width / columns
let mortar = CGFloat(size) * 0.0055

for row in 0..<rows {
    let y = leafRect.minY + CGFloat(row) * rowHeight
    let stagger = row.isMultiple(of: 2) ? 0 : brickWidth / 2
    for column in -1...Int(columns) + 1 {
        let x = leafRect.minX + CGFloat(column) * brickWidth + stagger
        let brick = CGRect(
            x: x + mortar, y: y + mortar,
            width: brickWidth - mortar * 2, height: rowHeight - mortar * 2
        )
        context.setFillColor(brickColour(seed: row * 37 + column * 11))
        context.fill(brick)
    }
}
context.restoreGState()

// No keyline. Brick against asphalt carries enough contrast on its own, and
// a stroke only thickens the thin points back toward mush.

// MARK: - Write

let outputDirectory = "Sources/Resources/Assets.xcassets/AppIcon.appiconset"
let outputPath = "\(outputDirectory)/AppIcon-1024.png"

guard let image = context.makeImage() else {
    FileHandle.standardError.write(Data("could not render image\n".utf8))
    exit(1)
}

try? FileManager.default.createDirectory(
    atPath: outputDirectory, withIntermediateDirectories: true
)

guard let destination = CGImageDestinationCreateWithURL(
    URL(fileURLWithPath: outputPath) as CFURL, UTType.png.identifier as CFString, 1, nil
) else {
    FileHandle.standardError.write(Data("could not open \(outputPath)\n".utf8))
    exit(1)
}

CGImageDestinationAddImage(destination, image, nil)
guard CGImageDestinationFinalize(destination) else {
    FileHandle.standardError.write(Data("could not write png\n".utf8))
    exit(1)
}

print("Wrote \(outputPath) at \(size)x\(size)")
