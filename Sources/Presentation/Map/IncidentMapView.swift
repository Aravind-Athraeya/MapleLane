import MapKit
import SwiftUI

public struct IncidentMapView: View {

    @StateObject private var viewModel: IncidentMapViewModel

    public init(dependencies: AppDependencies) {
        _viewModel = StateObject(wrappedValue: IncidentMapViewModel(dependencies: dependencies))
    }

    public var body: some View {
        NavigationStack {
            ZStack(alignment: .bottom) {
                // iOS 16 Map API. iOS 17 replaces this with MapContentBuilder,
                // which is unavailable on this toolchain.
                Map(
                    coordinateRegion: $viewModel.region,
                    annotationItems: viewModel.visibleIncidents
                ) { incident in
                    MapAnnotation(coordinate: incident.coordinate.clCoordinate) {
                        IncidentPin(
                            incident: incident,
                            isSelected: viewModel.selectedIncident?.id == incident.id
                        )
                        .onTapGesture {
                            withAnimation(.spring(response: 0.3)) {
                                viewModel.selectedIncident =
                                    viewModel.selectedIncident?.id == incident.id ? nil : incident
                            }
                        }
                    }
                }
                .ignoresSafeArea(edges: .top)

                if let selected = viewModel.selectedIncident {
                    IncidentRow(incident: selected)
                        .cardStyle()
                        .padding(Theme.Spacing.m)
                        .transition(.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .navigationTitle("Incident map")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .navigationBarTrailing) {
                    Menu {
                        Button("All types") { viewModel.kindFilter = nil }
                        Divider()
                        ForEach(Incident.Kind.allCases, id: \.self) { kind in
                            Button(kind.displayName) { viewModel.kindFilter = kind }
                        }
                    } label: {
                        Image(systemName: viewModel.kindFilter == nil
                              ? "line.3.horizontal.decrease.circle"
                              : "line.3.horizontal.decrease.circle.fill")
                    }
                }
                ToolbarItem(placement: .navigationBarLeading) {
                    Button {
                        withAnimation { viewModel.recentre() }
                    } label: {
                        Image(systemName: "scope")
                    }
                }
            }
            .task { await viewModel.load() }
        }
    }
}

private struct IncidentPin: View {
    let incident: Incident
    let isSelected: Bool

    var body: some View {
        ZStack {
            Circle()
                .fill(incident.kind.tint)
                .frame(width: isSelected ? 40 : 30, height: isSelected ? 40 : 30)
                .shadow(radius: 3, y: 1)
            Image(systemName: incident.kind.iconName)
                .font(.system(size: isSelected ? 18 : 13, weight: .bold))
                .foregroundColor(.white)
        }
        .overlay(
            Circle().stroke(Color.white, lineWidth: 2)
                .frame(width: isSelected ? 40 : 30, height: isSelected ? 40 : 30)
        )
    }
}

struct IncidentMapView_Previews: PreviewProvider {
    static var previews: some View {
        IncidentMapView(dependencies: .preview())
    }
}
