#!/usr/bin/env swift

// Draws the Maple Lane app icon: a four-leaf clover cut from a course of
// maple-amber bricks, on asphalt.
//
// The silhouette is a clover rather than a maple leaf because a maple's spikes
// vanish at home-screen size, while rounded lobes only get softer. The bricks
// and the amber are what carry the name.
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

// MARK: - The clover

/// Four rounded leaflets around a centre, each notched at its tip, plus a stem.
///
/// Rounded lobes beat the sharp maple points at icon sizes: a spike thinner
/// than a couple of pixels disappears into the background at 60 points, while
/// a curve just gets softer.
func leafletPath(centre: CGPoint, angle: CGFloat, length: CGFloat, halfWidth: CGFloat) -> CGPath {
    let path = CGMutablePath()
    let direction = CGPoint(x: cos(angle), y: sin(angle))
    let perpendicular = CGPoint(x: -direction.y, y: direction.x)

    /// A point `along` the leaflet's axis and `across` it, from the centre.
    func point(_ along: CGFloat, _ across: CGFloat) -> CGPoint {
        CGPoint(
            x: centre.x + direction.x * length * along + perpendicular.x * halfWidth * across,
            y: centre.y + direction.y * length * along + perpendicular.y * halfWidth * across
        )
    }

    let base = point(0, 0)
    let tipLeft = point(0.97, 0.38)
    let notch = point(0.76, 0)
    let tipRight = point(0.97, -0.38)

    path.move(to: base)
    // Out along one side and round the shoulder.
    path.addCurve(to: tipLeft, control1: point(0.14, 0.62), control2: point(0.82, 1.00))
    // The notch at the tip, which is what makes it read as clover.
    path.addCurve(to: notch, control1: point(1.02, 0.16), control2: point(0.90, 0.09))
    path.addCurve(to: tipRight, control1: point(0.90, -0.09), control2: point(1.02, -0.16))
    // Back down the other side.
    path.addCurve(to: base, control1: point(0.82, -1.00), control2: point(0.14, -0.62))
    path.closeSubpath()
    return path
}

func cloverPath(in rect: CGRect) -> CGPath {
    let path = CGMutablePath()
    let centre = CGPoint(x: rect.midX, y: rect.midY + rect.height * 0.055)
    let length = min(rect.width, rect.height) * 0.455
    let halfWidth = length * 0.60

    // Leaflets on the diagonals, so the clover fills a square icon evenly and
    // leaves a clean gap at the bottom for the stem.
    for angle in stride(from: CGFloat.pi / 4, to: CGFloat.pi * 2, by: CGFloat.pi / 2) {
        path.addPath(leafletPath(centre: centre, angle: angle,
                                 length: length, halfWidth: halfWidth))
    }

    // Stem: a slight curve, tapering, short enough not to dangle.
    let stemWidth = length * 0.115
    let stemFoot = CGPoint(x: centre.x - length * 0.10, y: rect.minY + rect.height * 0.015)
    path.move(to: CGPoint(x: centre.x + stemWidth, y: centre.y))
    path.addCurve(
        to: CGPoint(x: stemFoot.x + stemWidth * 0.62, y: stemFoot.y),
        control1: CGPoint(x: centre.x + stemWidth, y: centre.y - length * 0.55),
        control2: CGPoint(x: stemFoot.x + stemWidth * 1.5, y: stemFoot.y + length * 0.30)
    )
    path.addLine(to: CGPoint(x: stemFoot.x - stemWidth * 0.30, y: stemFoot.y))
    path.addCurve(
        to: CGPoint(x: centre.x - stemWidth, y: centre.y),
        control1: CGPoint(x: stemFoot.x + stemWidth * 0.5, y: stemFoot.y + length * 0.34),
        control2: CGPoint(x: centre.x - stemWidth, y: centre.y - length * 0.55)
    )
    path.closeSubpath()

    return path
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

// The clover, inset so it breathes inside the rounded mask iOS applies.
let leafRect = canvas.insetBy(dx: CGFloat(size) * 0.085, dy: CGFloat(size) * 0.075)
let leaf = cloverPath(in: leafRect)

context.saveGState()
context.addPath(leaf)
context.clip()

// Brick bond inside the clover. Deliberately few, large courses: a fine grid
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

// No keyline. The path holds four overlapping leaflets plus a stem, so
// stroking it outlines every sub-path — including the arcs buried inside the
// clover, which come out as stray lines across the middle. The brick against
// asphalt carries enough contrast on its own.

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
