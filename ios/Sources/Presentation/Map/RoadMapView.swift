import MapKit
import SwiftUI

public struct RoadMapView: View {

    @StateObject private var viewModel: RoadMapViewModel
    @Binding private var selection: RootTabView.Tab

    public init(dependencies: AppDependencies, selection: Binding<RootTabView.Tab>) {
        _viewModel = StateObject(wrappedValue: RoadMapViewModel(dependencies: dependencies))
        _selection = selection
    }

    private var markers: [MapMarker] {
        viewModel.hotspots.map(MapMarker.hotspot)
            + (viewModel.showsDrivers ? viewModel.nearbyDrivers.map(MapMarker.driver) : [])
    }

    public var body: some View {
        NavigationStack {
            ZStack(alignment: .bottom) {
                // iOS 16 Map API. iOS 17 replaces this with MapContentBuilder,
                // which is unavailable on this toolchain.
                Map(
                    coordinateRegion: $viewModel.region,
                    annotationItems: markers
                ) { marker in
                    MapAnnotation(coordinate: marker.coordinate.clCoordinate) {
                        switch marker {
                        case .driver(let driver):
                            DriverPin(driver: driver)
                        case .hotspot(let hotspot):
                            HotspotPin(hotspot: hotspot)
                                .onTapGesture {
                                    withAnimation(.spring(response: 0.3)) {
                                        viewModel.selectedHotspot =
                                            viewModel.selectedHotspot?.id == hotspot.id ? nil : hotspot
                                    }
                                }
                        }
                    }
                }
                .ignoresSafeArea(edges: .top)
                .overlay(alignment: .top) {
                    if viewModel.isUsingFallback {
                        locationNotice
                    }
                }

                bottomPanel
            }
            .navigationTitle("On the road")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .navigationBarLeading) {
                    Button {
                        withAnimation { viewModel.recentre() }
                    } label: {
                        Image(systemName: "scope")
                    }
                }
                ToolbarItem(placement: .navigationBarTrailing) {
                    Button {
                        viewModel.showsDrivers.toggle()
                    } label: {
                        Image(systemName: viewModel.showsDrivers
                              ? "person.2.fill" : "person.2.slash.fill")
                    }
                }
            }
            .task { await viewModel.load() }
        }
    }

    /// Says the map is not centred on the driver.
    ///
    /// A map that quietly shows the wrong city looks exactly like one that is
    /// right, so the absence of a fix has to be stated rather than implied.
    private var locationNotice: some View {
        Text("No location fix — showing Mount Hope")
            .font(.footnote)
            .padding(.horizontal, Theme.Spacing.m)
            .padding(.vertical, Theme.Spacing.s)
            .background(.ultraThinMaterial, in: Capsule())
            .padding(.top, Theme.Spacing.s)
    }

    // MARK: Bottom panel

    private var bottomPanel: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.s) {
            if let hotspot = viewModel.selectedHotspot ?? viewModel.nearestHotspot {
                HStack(alignment: .top) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(hotspot.name)
                            .font(.subheadline.weight(.semibold))
                            .foregroundColor(Theme.Palette.paint)
                        Text(viewModel.distanceText(to: hotspot))
                            .font(.caption)
                            .foregroundColor(Theme.Palette.paintDim)
                    }
                    Spacer()
                    Text(hotspot.severity.displayName.uppercased())
                        .font(.system(size: 10, weight: .bold, design: .monospaced))
                        .foregroundColor(Theme.Palette.asphalt900)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(RoundedRectangle(cornerRadius: 4).fill(hotspot.severity.tint))
                }

                HStack(spacing: Theme.Spacing.s) {
                    figure("\(hotspot.totalCollisions)", "collisions in \(hotspot.yearsOfData) yrs")
                    if let peak = hotspot.peakWindow {
                        figure(hourRange(peak.startHour, peak.endHour), "peak window")
                    }
                    figure("\(Int((hotspot.rearEndShare * 100).rounded()))%", "rear-end")
                }
            }

            if viewModel.learnerCount > 0 && viewModel.showsDrivers {
                Divider().overlay(Theme.Palette.asphalt600)
                HStack(spacing: Theme.Spacing.s) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .foregroundColor(ExperienceBand.learning.tint)
                    Text(viewModel.learnerCount == 1
                         ? "1 learning driver nearby"
                         : "\(viewModel.learnerCount) learning drivers nearby")
                        .font(.caption)
                        .foregroundColor(Theme.Palette.paintDim)
                    Spacer()
                    Button("Drive mode") { selection = .drive }
                        .font(.caption.weight(.semibold))
                }
            }
        }
        .padding(Theme.Spacing.m)
        .background(Theme.Palette.asphalt800)
        .overlay(Rectangle().frame(height: 1).foregroundColor(Theme.Palette.asphalt600), alignment: .top)
    }

    private func figure(_ value: String, _ caption: String) -> some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(value)
                .font(.system(size: 17, weight: .semibold, design: .monospaced))
                .foregroundColor(Theme.Palette.paint)
            Text(caption)
                .font(.system(size: 9))
                .foregroundColor(Theme.Palette.paintFaint)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func hourRange(_ start: Int, _ end: Int) -> String {
        func label(_ hour: Int) -> String {
            let h = hour % 12 == 0 ? 12 : hour % 12
            return "\(h)"
        }
        let suffix = start < 12 ? "am" : "pm"
        return "\(label(start))–\(label(end))\(suffix)"
    }
}

// MARK: - Pins

private struct DriverPin: View {
    let driver: NearbyDriver

    var body: some View {
        ZStack {
            Circle()
                .fill(driver.band.tint)
                .frame(width: driver.band == .learning ? 30 : 26,
                       height: driver.band == .learning ? 30 : 26)
            Text(driver.licenceClass.displayName)
                .font(.system(size: 10, weight: .bold, design: .monospaced))
                .foregroundColor(Theme.Palette.asphalt900)
        }
        .overlay(Circle().stroke(Theme.Palette.asphalt900, lineWidth: 2.5))
    }
}

private struct HotspotPin: View {
    let hotspot: CollisionHotspot

    private var diameter: CGFloat {
        switch hotspot.severity {
        case .low:      return 34
        case .moderate: return 46
        case .high:     return 58
        }
    }

    var body: some View {
        ZStack {
            Circle()
                .fill(hotspot.severity.tint.opacity(0.18))
                .frame(width: diameter, height: diameter)
            Circle()
                .fill(hotspot.severity.tint.opacity(0.32))
                .frame(width: diameter * 0.55, height: diameter * 0.55)
            Image(systemName: "car.2.fill")
                .font(.system(size: 11))
                .foregroundColor(Theme.Palette.paint)
        }
    }
}

struct RoadMapView_Previews: PreviewProvider {
    static var previews: some View {
        RoadMapView(dependencies: .preview(), selection: .constant(.map))
            .preferredColorScheme(.dark)
    }
}
