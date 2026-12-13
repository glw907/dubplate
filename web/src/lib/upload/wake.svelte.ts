/**
 * The screen switch beside "Your uploads": while it is on and bytes are
 * sending, the page holds a screen wake lock, so a laptop or phone does
 * not sleep mid-upload. A browser without the Wake Lock API never shows
 * the switch. The browser drops the lock when the page is hidden, so it
 * is taken again when the page shows.
 */
export class WakeSwitch {
  /** Whether this browser can hold a screen wake lock. */
  readonly supported = typeof navigator !== 'undefined' && 'wakeLock' in navigator;
  on = $state(true);
  private lock: WakeLockSentinel | null = null;
  private wanted = false;

  /**
   * Holds the lock while `active` and the switch is on, and lets it go
   * otherwise. A release asked for while a request is still on its way
   * lets go of that lock once it arrives.
   */
  async hold(active: boolean): Promise<void> {
    this.wanted = active && this.on && this.supported;
    if (this.wanted && (this.lock === null || this.lock.released)) {
      let lock: WakeLockSentinel;
      try {
        lock = await navigator.wakeLock.request('screen');
      } catch {
        // A refusal (a hidden page, a battery saver) costs the lock only.
        return;
      }
      if (this.wanted) {
        // A second request that crossed this one leaves one lock, not two.
        if (this.lock !== null && !this.lock.released) await this.lock.release().catch(() => undefined);
        this.lock = lock;
      } else {
        await lock.release().catch(() => undefined);
      }
    } else if (!this.wanted && this.lock !== null) {
      const lock = this.lock;
      this.lock = null;
      await lock.release().catch(() => undefined);
    }
  }

  /** Takes the lock again when the page shows, if it is still wanted. */
  async visible(): Promise<void> {
    if (this.wanted && document.visibilityState === 'visible') await this.hold(true);
  }
}
