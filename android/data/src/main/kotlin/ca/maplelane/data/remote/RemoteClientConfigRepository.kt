package ca.maplelane.data.remote

import ca.maplelane.domain.repositories.ClientConfigRepository
import ca.maplelane.domain.valueobjects.ClientConfig
import ca.maplelane.domain.valueobjects.MapRenderer
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
private data class ClientConfigDto(
    @SerialName("map_renderer") val mapRenderer: String = "schematic",
    @SerialName("routing_provider") val routingProvider: String = "local",
    @SerialName("routes_are_approximate") val routesAreApproximate: Boolean = true
)

class RemoteClientConfigRepository(private val client: ApiClient) : ClientConfigRepository {

    override suspend fun current(): ClientConfig {
        // The platform is sent because the answer differs by platform:
        // MapKit exists on iOS and not here, so one setting could not
        // serve both apps.
        val dto: ClientConfigDto = client.decode(
            client.get("client-config", mapOf("platform" to "android"))
        )
        return ClientConfig(
            mapRenderer = MapRenderer.fromWire(dto.mapRenderer),
            routingProvider = dto.routingProvider,
            routesAreApproximate = dto.routesAreApproximate
        )
    }
}
