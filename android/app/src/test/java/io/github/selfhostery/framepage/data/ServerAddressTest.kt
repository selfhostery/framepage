package io.github.selfhostery.framepage.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerAddressTest {
    @Test
    fun parsesWhatPeopleType() {
        assertEquals("https://framepage.example.com/", ServerAddress.parse("framepage.example.com").toString())
        assertEquals("https://framepage.example.com/", ServerAddress.parse("  https://framepage.example.com  ").toString())
        assertEquals("http://192.168.1.5:4080/", ServerAddress.parse("http://192.168.1.5:4080").toString())
        assertEquals("https://example.com/framepage/", ServerAddress.parse("example.com/framepage").toString())
        assertEquals("https://example.com/", ServerAddress.parse("https://example.com/?x=1#top").toString())
    }

    @Test
    fun refusesWhatIsNotAnAddress() {
        assertNull(ServerAddress.parse(""))
        assertNull(ServerAddress.parse("   "))
        assertNull(ServerAddress.parse("ftp://example.com"))
        assertNull(ServerAddress.parse("http://"))
    }

    @Test
    fun showsTheAddressWithoutScheme() {
        assertEquals("framepage.example.com", ServerAddress.display(ServerAddress.parse("https://framepage.example.com")!!))
        assertEquals("192.168.1.5:4080", ServerAddress.display(ServerAddress.parse("http://192.168.1.5:4080/")!!))
        assertEquals("example.com/framepage", ServerAddress.display(ServerAddress.parse("example.com/framepage/")!!))
    }

    @Test
    fun plainHttpIsTold() {
        assertTrue(ServerAddress.isPlainHttp("http://192.168.1.5"))
        assertTrue(ServerAddress.isPlainHttp(" HTTP://nas.local"))
        assertFalse(ServerAddress.isPlainHttp("https://example.com"))
        assertFalse(ServerAddress.isPlainHttp("example.com"))
    }
}
