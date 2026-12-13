#!/usr/bin/env swift

// Draws the Maple Lane app icon: the clover from a deck of cards, cut from a
// course of maple-amber bricks, on asphalt.
//
// A club rather than a maple leaf because a maple's spikes vanish at
// home-screen size; three bold circles do not. The brick and the amber are
// what carry the name.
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

/// The clubs suit: three circular lobes at 120 degrees, plus a flared stem.
///
/// Three bold circles is about the most legible silhouette there is at icon
/// size, which is exactly why a deck of cards has used it since the fifteenth
/// century. It survives being shrunk far better than anything with points.
func cloverPath(in rect: CGRect) -> CGPath {
    let path = CGMutablePath()
    let square = min(rect.width, rect.height)
    let centre = CGPoint(x: rect.midX, y: rect.midY + square * 0.085)

    let lobeRadius = square * 0.213
    // Slightly less than two radii apart, so neighbouring lobes merge into one
    // silhouette instead of reading as three separate dots.
    let lobeDistance = lobeRadius * 1.19

    // Top, lower left, lower right.
    for angle in [CGFloat.pi / 2, CGFloat.pi * 7 / 6, CGFloat.pi * 11 / 6] {
        let lobe = CGPoint(
            x: centre.x + cos(angle) * lobeDistance,
            y: centre.y + sin(angle) * lobeDistance
        )
        path.addEllipse(in: CGRect(
            x: lobe.x - lobeRadius, y: lobe.y - lobeRadius,
            width: lobeRadius * 2, height: lobeRadius * 2
        ))
    }

    // Stem: narrow where it leaves the lobes, flaring to a wide foot, with the
    // concave sides that make a club a club rather than a lollipop.
    let neckHalf = lobeRadius * 0.17
    let footHalf = lobeRadius * 0.74
    let top = centre.y + lobeRadius * 0.10
    let foot = rect.minY + square * 0.055

    path.move(to: CGPoint(x: centre.x + neckHalf, y: top))
    path.addCurve(
        to: CGPoint(x: centre.x + footHalf, y: foot),
        control1: CGPoint(x: centre.x + neckHalf * 1.1, y: top - (top - foot) * 0.45),
        control2: CGPoint(x: centre.x + footHalf * 0.42, y: foot + (top - foot) * 0.10)
    )
    path.addQuadCurve(
        to: CGPoint(x: centre.x - footHalf, y: foot),
        control: CGPoint(x: centre.x, y: foot + (top - foot) * 0.16)
    )
    path.addCurve(
        to: CGPoint(x: centre.x - neckHalf, y: top),
        control1: CGPoint(x: centre.x - footHalf * 0.42, y: foot + (top - foot) * 0.10),
        control2: CGPoint(x: centre.x - neckHalf * 1.1, y: top - (top - foot) * 0.45)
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
