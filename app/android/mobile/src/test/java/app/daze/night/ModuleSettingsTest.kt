package app.daze.night

import app.daze.night.data.sources.module.ModuleManager
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Test

class ModuleSettingsTest {
    @Test
    fun `module settings preserve quotes backslashes and newlines as data`() {
        val key = "token\"\\"
        val value = "quoted \"value\"\npath\\segment"
        val context = Json.parseToJsonElement(ModuleManager().contextArg(mapOf(key to value)))
        assertEquals(value, context.jsonObject.getValue("settings").jsonObject
            .getValue(key).jsonObject.getValue("value").jsonPrimitive.content)
    }
}
