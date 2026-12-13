package ca.maplelane.app

import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccountCircle
import androidx.compose.material.icons.filled.BarChart
import androidx.compose.material.icons.filled.DirectionsCar
import androidx.compose.material.icons.filled.Map
import androidx.compose.material.icons.rounded.AccountCircle
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import ca.maplelane.app.designsystem.Palette
import ca.maplelane.app.presentation.drive.DriveScreen
import ca.maplelane.app.presentation.insights.InsightsScreen
import ca.maplelane.app.presentation.map.RoadMapScreen
import ca.maplelane.app.presentation.profile.ProfileScreen

/**
 * The four-tab shell.
 *
 * An enum rather than loose integers, so adding a tab is a compiler error
 * everywhere it matters.
 */
enum class Tab(val title: String, val icon: ImageVector) {
    Profile("Profile", Icons.Rounded.AccountCircle),
    Map("Map", Icons.Filled.Map),
    Drive("Drive", Icons.Filled.DirectionsCar),
    Insights("Insights", Icons.Filled.BarChart)
}

@Composable
fun RootScreen(dependencies: AppDependencies) {
    var selected by remember { mutableStateOf(Tab.Map) }

    Scaffold(
        containerColor = Palette.Asphalt900,
        bottomBar = {
            NavigationBar(containerColor = Palette.Asphalt800) {
                Tab.values().forEach { tab ->
                    NavigationBarItem(
                        selected = selected == tab,
                        onClick = { selected = tab },
                        icon = { Icon(tab.icon, contentDescription = tab.title) },
                        label = { Text(tab.title) },
                        colors = NavigationBarItemDefaults.colors(
                            selectedIconColor = Palette.Brick,
                            selectedTextColor = Palette.Brick,
                            unselectedIconColor = Palette.PaintFaint,
                            unselectedTextColor = Palette.PaintFaint,
                            indicatorColor = Palette.Asphalt700
                        )
                    )
                }
            }
        }
    ) { padding ->
        when (selected) {
            Tab.Profile -> ProfileScreen(dependencies, Modifier.padding(padding))
            Tab.Map -> RoadMapScreen(dependencies, Modifier.padding(padding)) { selected = Tab.Drive }
            Tab.Drive -> DriveScreen(dependencies, Modifier.padding(padding))
            Tab.Insights -> InsightsScreen(dependencies, Modifier.padding(padding))
        }
    }
}
