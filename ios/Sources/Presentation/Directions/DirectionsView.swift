import SwiftUI

/// Directions, with the collision history attached.
///
/// The step list is the part every map app has. The hazard rows interleaved
/// into it are the part none of them has, and the reason this screen routes
/// through Maple Lane rather than handing off to Apple Maps: a junction is
/// shown where you reach it, with how bad it is and whether you arrive in
/// the two hours it is at its worst.
struct DirectionsView: View {

    @StateObject private var viewModel: DirectionsViewModel

    init(dependencies: AppDependencies) {
        _viewModel = StateObject(wrappedValue: DirectionsViewModel(dependencies: dependencies))
    }

    var body: some View {
        NavigationView {
            VStack(spacing: 0) {
                mapPane
                    .frame(height: 300)
                    .overlay(alignment: .bottomLeading) { attribution }
                    .overlay(alignment: .topTrailing) { rendererPicker }

                if let route = viewModel.selectedRoute {
                    routeList(route)
                } else {
                    placeholder
                }
            }
            .navigationTitle("Directions")
            .navigationBarTitleDisplayMode(.inline)
            .task { await viewModel.load() }
        }
    }

    // MARK: Map

    @ViewBuilder
    private var mapPane: some View {
        if viewModel.renderer == .schematic {
            SchematicRouteView(
                route: viewModel.selectedRoute, from: viewModel.from, to: viewModel.to)
        } else if viewModel.renderer == .google {
            #if GOOGLE_MAPS
            if GoogleMapsBootstrap.isAvailable {
                GoogleRouteMapView(
                    route: viewModel.selectedRoute, from: viewModel.from, to: viewModel.to)
            } else {
                googleUnavailable(
                    title: "No Google Maps key",
                    detail: "Put the key in ios/Secrets/maps.key and re-run "
                        + "Tools/generate_project.py.")
            }
            #else
            googleUnavailable(
                title: "Google Maps SDK is not linked in this build",
                detail: "Run Tools/fetch_google_maps.sh, then "
                    + "Tools/generate_project.py.")
            #endif
        } else {
            RouteMapView(
                renderer: viewModel.renderer,
                route: viewModel.selectedRoute,
                from: viewModel.from,
                to: viewModel.to)
        }
    }

    /// Google is configurable but not linked, and the screen says which.
    ///
    /// A silent fallback to Apple here would be the worst outcome: the
    /// deployment would believe it had switched vendor, the bill would say
    /// otherwise, and the attribution on screen would be wrong.
    private func googleUnavailable(title: String, detail: String) -> some View {
        VStack(spacing: Theme.Spacing.s) {
            Image(systemName: "map.circle")
                .font(.system(size: 40))
                .foregroundColor(Theme.Palette.paint.opacity(0.4))
            Text(title)
                .font(.subheadline)
                .multilineTextAlignment(.center)
                .foregroundColor(Theme.Palette.paint)
            Text(detail)
                .font(.caption)
                .multilineTextAlignment(.center)
                .foregroundColor(Theme.Palette.paint.opacity(0.6))
                .padding(.horizontal, Theme.Spacing.l)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.Palette.asphalt800)
    }

    @ViewBuilder
    private var attribution: some View {
        if let notice = viewModel.renderer.attribution {
            Text(notice)
                .font(.caption2)
                .padding(.horizontal, 6)
                .padding(.vertical, 3)
                .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 4))
                .padding(6)
        }
    }

    private var rendererPicker: some View {
        Menu {
            ForEach(MapRenderer.allCases, id: \.self) { option in
                Button {
                    viewModel.renderer = option
                } label: {
                    if option == viewModel.renderer {
                        Label(option.displayName, systemImage: "checkmark")
                    } else {
                        Text(option.displayName)
                    }
                }
            }
        } label: {
            HStack(spacing: 4) {
                Image(systemName: "square.stack.3d.up")
                Text(viewModel.renderer.displayName).font(.caption).bold()
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(.ultraThinMaterial, in: Capsule())
        }
        .padding(8)
    }

    // MARK: Steps

    private func routeList(_ route: Route) -> some View {
        List {
            Section {
                ForEach(viewModel.routes) { option in
                    Button {
                        viewModel.selectedRouteID = option.id
                    } label: {
                        routeOption(option, isSelected: option.id == route.id)
                    }
                    .buttonStyle(.plain)
                }
            } footer: {
                Text(viewModel.provenance).font(.caption)
            }

            Section("Steps") {
                ForEach(route.steps) { step in
                    stepRow(step, on: route)
                }
            }
        }
        .listStyle(.insetGrouped)
    }

    private func routeOption(_ route: Route, isSelected: Bool) -> some View {
        HStack(alignment: .top) {
            Image(systemName: isSelected ? "largecircle.fill.circle" : "circle")
                .foregroundColor(isSelected ? Theme.Palette.brick : .secondary)
            VStack(alignment: .leading, spacing: 3) {
                Text(route.summary).font(.headline)
                Text("\(route.durationText) · \(route.distanceText)")
                    .font(.subheadline).foregroundColor(.secondary)

                if route.hazards.isEmpty {
                    Label("No recorded hotspots on this route", systemImage: "checkmark.shield")
                        .font(.caption).foregroundColor(.green)
                } else {
                    Label(
                        hazardSummary(route),
                        systemImage: "exclamationmark.triangle.fill")
                        .font(.caption)
                        .foregroundColor(route.peakWindowHazards.isEmpty ? .orange : Theme.Palette.brick)
                }
            }
        }
        .padding(.vertical, 2)
    }

    private func hazardSummary(_ route: Route) -> String {
        let count = route.hazards.count
        let noun = count == 1 ? "hotspot" : "hotspots"
        if route.peakWindowHazards.isEmpty {
            return "\(count) \(noun) on this route"
        }
        return "\(count) \(noun) — \(route.peakWindowHazards.count) in its worst window"
    }

    /// A step, with any hazard that falls on it shown underneath.
    private func stepRow(_ step: RouteStep, on route: Route) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Text(step.instruction)
                Spacer(minLength: Theme.Spacing.s)
                Text(step.distanceText)
                    .font(.caption.monospacedDigit())
                    .foregroundColor(.secondary)
            }

            ForEach(hazards(on: step, of: route)) { hazard in
                HStack(alignment: .top, spacing: 6) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .foregroundColor(hazard.isInPeakWindow ? Theme.Palette.brick : .orange)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(hazard.name).font(.caption).bold()
                        Text(hazardDetail(hazard))
                            .font(.caption2).foregroundColor(.secondary)
                    }
                }
                .padding(.leading, 2)
            }
        }
        .padding(.vertical, 2)
    }

    private func hazardDetail(_ hazard: RouteHazard) -> String {
        var detail = "\(hazard.totalCollisions) collisions · \(hazard.severityDisplayName)"
        if hazard.isInPeakWindow, let window = hazard.peakWindowLabel {
            detail += " · you arrive during \(window), its worst window"
        } else if let window = hazard.peakWindowLabel {
            detail += " · worst \(window)"
        }
        if hazard.isPlaceholder { detail += " · placeholder figures" }
        return detail
    }

    /// Which hazards belong to this step, by distance along the route.
    private func hazards(on step: RouteStep, of route: Route) -> [RouteHazard] {
        guard let index = route.steps.firstIndex(of: step) else { return [] }
        let before = route.steps.prefix(index).reduce(0) { $0 + $1.distanceMetres }
        let after = before + step.distanceMetres
        return route.hazards.filter {
            $0.distanceAlongRouteMetres >= before && $0.distanceAlongRouteMetres < after
        }
    }

    private var placeholder: some View {
        VStack(spacing: Theme.Spacing.s) {
            if case .failed(let message) = viewModel.state {
                Text(message).foregroundColor(.secondary)
            } else {
                ProgressView()
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}
