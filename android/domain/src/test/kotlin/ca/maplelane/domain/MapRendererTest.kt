package ca.maplelane.domain

import ca.maplelane.domain.valueobjects.ClientConfig
import ca.maplelane.domain.valueobjects.MapRenderer
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * Which map this app draws, and what it does when told to draw one it
 * cannot. Mirrors the renderer cases in DirectionsTests.swift.
 */
class MapRendererTest {

    @Test
    fun `the service's words map to renderers`() {
        assertEquals(MapRenderer.SCHEMATIC, MapRenderer.fromWire("schematic"))
        assertEquals(MapRenderer.OPEN_STREET_MAP, MapRenderer.fromWire("osm"))
        assertEquals(MapRenderer.GOOGLE, MapRenderer.fromWire("google"))
    }

    /**
     * The case that is easy to get wrong. A deployment can legitimately
     * choose Apple — it is choosing it for iOS — and this app has no
     * MapKit to honour that with. Drawing what it can beats drawing
     * nothing, and beats crashing.
     */
    @Test
    fun `Apple is a valid choice this platform cannot draw`() {
        assertEquals(
            MapRenderer.SCHEMATIC, MapRenderer.fromWire("apple"),
            "MapKit does not exist on Android; fall back rather than fail"
        )
    }

    @Test
    fun `an unknown renderer falls back rather than failing`() {
        for (unknown in listOf("mapbox", "here", "", "  ", null, "GOOGLE", "Google")) {
            assertEquals(
                MapRenderer.SCHEMATIC, MapRenderer.fromWire(unknown),
                "the service may be newer than the app, so $unknown must not break it"
            )
        }
    }

    @Test
    fun `whitespace around a real value is tolerated`() {
        assertEquals(MapRenderer.GOOGLE, MapRenderer.fromWire("  google  "))
    }

    @Test
    fun `attribution is required by every vendor and by no one else`() {
        assertFalse(MapRenderer.SCHEMATIC.requiresAttribution)
        assertNull(MapRenderer.SCHEMATIC.attribution)

        for (vendor in listOf(MapRenderer.APPLE, MapRenderer.OPEN_STREET_MAP, MapRenderer.GOOGLE)) {
            assertTrue(vendor.requiresAttribution, "$vendor has terms")
        }

        // Google and Apple draw their own logos; OpenStreetMap does not.
        assertEquals("© OpenStreetMap contributors", MapRenderer.OPEN_STREET_MAP.attribution)
        assertNull(MapRenderer.GOOGLE.attribution)
    }

    @Test
    fun `the fallback config needs no vendor and promises nothing`() {
        val fallback = ClientConfig.FALLBACK
        assertEquals(MapRenderer.SCHEMATIC, fallback.mapRenderer)
        assertTrue(
            fallback.routesAreApproximate,
            "before the service answers, a route must not be presented as directions"
        )
    }
}
