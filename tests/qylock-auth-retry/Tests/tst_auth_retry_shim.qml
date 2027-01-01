import QtQuick
import QtTest
import "../../../ryoku/lockscreen/qylock/quickshell-lockscreen/shim" as Lock
import Quickshell.Services.Pam
import Quickshell

TestCase {
    name: "QylockAuthRetryShim"
    when: windowShown
    visible: true
    width: 320
    height: 240

    function cleanup() {
        Quickshell.faceLock = ""
    }

    function test_facelock_uses_fixed_pam_services_data() {
        return [
            {tag: "default", value: "", service: "ryoku-lock-pw"},
            {tag: "opt-in", value: "on", service: "ryoku-lock-pw-facelock"},
            {tag: "arbitrary-service", value: "other", service: "ryoku-lock-pw"}
        ]
    }

    function test_facelock_uses_fixed_pam_services(data) {
        Quickshell.faceLock = data.value
        const shim = createTemporaryObject(shimComponent, this)
        verify(shim !== null)
        const password = PamRegistry.find(data.service)
        verify(password !== null)
        shim.armWhenReady = true
        shim.loginSessionActive = true
        password.active = true
        password.responseRequired = true
        shim.sddm.login("test-user", "test-password", 0)
        compare(password.lastResponse, "test-password")
    }

    function waitingPassword(shim) {
        shim.armWhenReady = true
        shim.loginSessionActive = true
        shim.fpHasFingers = true
        const password = PamRegistry.find("ryoku-lock-pw")
        verify(password !== null)
        password.active = true
        password.responseRequired = true
        return password
    }

    function test_suspend_parks_fingerprint_without_disturbing_password() {
        const shim = createTemporaryObject(shimComponent, this)
        verify(shim !== null)
        const password = waitingPassword(shim)
        const fingerprint = PamRegistry.find("ryoku-lock")
        verify(fingerprint !== null)
        fingerprint.active = true
        shim.applySleep(true)
        verify(shim.fpAsleep)
        verify(!fingerprint.active)
        verify(password.active)
        shim.noteFpFailure()
        compare(shim.fpFastFails, 0)
        shim.applySleep(false)
        verify(shim.fpAsleep)
        tryCompare(shim, "fpAsleep", false, 3000)
        shim.fpArmTs = Date.now()
        shim.noteFpFailure()
        compare(shim.fpFastFails, 0)
        shim.fpWakeTs = Date.now() - shim.fpWakeGraceMs - 1
        shim.noteFpFailure()
        compare(shim.fpFastFails, 1)
        verify(password.active)
    }

    function test_default_off_preserves_empty_submission() {
        const shim = createTemporaryObject(shimComponent, this)
        verify(shim !== null)
        shim.authRetryEnabled = false
        const password = waitingPassword(shim)

        shim.sddm.login("test-user", "", 0)

        compare(password.abortCount, 0)
        compare(password.respondCount, 1)
        compare(password.lastResponse, "")
    }


    function test_opt_in_empty_submit_restarts_waiting_password_conversation() {
        const shim = createTemporaryObject(shimComponent, this)
        verify(shim !== null)
        shim.authRetryEnabled = true
        const password = waitingPassword(shim)

        shim.sddm.login("test-user", "", 0)

        compare(password.abortCount, 1)
        compare(password.startCount, 1)
        compare(password.respondCount, 0)
    }

    function test_nonempty_password_wins_when_retry_enabled() {
        const shim = createTemporaryObject(shimComponent, this)
        verify(shim !== null)
        shim.authRetryEnabled = true
        const password = waitingPassword(shim)

        shim.sddm.login("test-user", "secret", 0)

        compare(password.abortCount, 0)
        compare(password.respondCount, 1)
        compare(password.lastResponse, "secret")
    }

    function test_security_key_ownership_inhibits_retry_without_consuming_pin() {
        const shim = createTemporaryObject(shimComponent, this)
        verify(shim !== null)
        shim.authRetryEnabled = true
        shim.keyEnabled = true
        shim.keyState = "pin"
        const password = waitingPassword(shim)
        const key = PamRegistry.find("ryoku-lock-key")
        verify(key !== null)
        key.active = true
        key.responseRequired = true

        shim.sddm.login("test-user", "", 0)

        compare(password.abortCount, 0)
        compare(password.respondCount, 0)
        compare(key.respondCount, 0)
        compare(key.abortCount, 0)
    }

    // The helper that asks PAM can hang: before its prompt, or on a password it
    // was given. Either way the lock has to take the next right one.
    function lockedShim() {
        const shim = createTemporaryObject(shimComponent, this)
        verify(shim !== null)
        shim.armWhenReady = true
        shim.loginSessionActive = true
        const password = PamRegistry.find("ryoku-lock-pw")
        verify(password !== null)
        failures.target = shim.sddm
        failures.clear()
        return {shim: shim, password: password}
    }

    function test_check_that_never_asks_is_started_again() {
        const lock = lockedShim()
        lock.password.abort()
        const starts = lock.password.startCount
        lock.shim.sddm.login("test-user", "secret", 0)
        tryCompare(lock.password, "startCount", starts + 2, 8000)
        compare(lock.password.respondCount, 0)
        lock.password.responseRequired = true
        compare(lock.password.lastResponse, "secret")
        compare(lock.password.respondCount, 1)
        compare(failures.count, 0)
    }

    function test_unanswered_password_is_not_sent_twice() {
        const lock = lockedShim()
        lock.password.start()
        lock.password.responseRequired = true
        const aborts = lock.password.abortCount
        lock.shim.sddm.login("test-user", "wrong", 0)
        compare(lock.password.respondCount, 1)
        tryCompare(lock.password, "abortCount", aborts + 1, 8000)
        verify(lock.password.active)
        compare(failures.count, 1)
        lock.password.responseRequired = true
        compare(lock.password.respondCount, 1)
        lock.shim.sddm.login("test-user", "secret", 0)
        compare(lock.password.lastResponse, "secret")
        verify(!lock.shim.unlocked)
    }

    function test_password_typed_early_gets_the_whole_wait() {
        const lock = lockedShim()
        lock.password.abort()
        lock.shim.sddm.login("test-user", "secret", 0)
        const aborts = lock.password.abortCount
        wait(3500)
        lock.password.responseRequired = true
        compare(lock.password.respondCount, 1)
        wait(2500)
        compare(lock.password.abortCount, aborts)
        compare(failures.count, 0)
    }

    function test_idle_prompt_is_left_alone() {
        const lock = lockedShim()
        lock.password.start()
        lock.password.responseRequired = true
        const aborts = lock.password.abortCount
        wait(5600)
        compare(lock.password.abortCount, aborts)
        compare(failures.count, 0)
    }

    function probeOf(shim) {
        for (let i = 0; i < shim.data.length; ++i) {
            const command = shim.data[i] ? shim.data[i].command : undefined
            if (command && command.indexOf("check-lock") !== -1)
                return shim.data[i]
        }
        return null
    }

    function test_key_check_that_never_asks_is_started_again() {
        const lock = lockedShim()
        const key = PamRegistry.find("ryoku-lock-key")
        const probe = probeOf(lock.shim)
        verify(key !== null && probe !== null)
        key.start()
        probe.running = false
        tryCompare(key, "abortCount", 1, 8000)
        verify(probe.running)
        compare(failures.count, 0)
    }

    function test_key_waiting_for_the_person_is_left_alone() {
        const lock = lockedShim()
        const key = PamRegistry.find("ryoku-lock-key")
        key.start()
        lock.shim.keyState = "pin"
        wait(5600)
        compare(key.abortCount, 0)
    }

    SignalSpy { id: failures; signalName: "loginFailed" }

    Component { id: shimComponent; Lock.SddmShim {} }
}
