extra["dazeVersionCode"] = providers.gradleProperty("daze.versionCode").map(String::toInt).getOrElse(1)
extra["dazeVersionName"] = providers.gradleProperty("daze.versionName").getOrElse("2.0.0")

extra["dazeBetaSuffix"] = providers.gradleProperty("daze.nightlySuffix").getOrElse("")

plugins {
    id("com.android.application") version "9.5.3" apply false
    id("com.android.library") version "9.5.3" apply false
    id("org.jetbrains.kotlin.android") version "2.4.21" apply false
    id("org.jetbrains.kotlin.multiplatform") version "2.4.21" apply false
    id("org.jetbrains.kotlin.jvm") version "2.4.21" apply false
    id("org.jetbrains.kotlin.plugin.compose") version "2.4.21" apply false
    id("org.jetbrains.kotlin.plugin.serialization") version "2.4.21" apply false
    id("org.jetbrains.compose") version "1.12.2" apply false
}
