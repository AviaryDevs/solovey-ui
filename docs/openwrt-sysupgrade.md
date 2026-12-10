# OpenWrt firmware replacement and recovery

Firmware replacement and Solovey APK upgrades are separate operations. A
successful APK build or a bootable firmware image does not qualify the installed
firewall, kernel modules, or storage lifecycle for that combination.

## R76S with OpenWrt on microSD

On the previously tested OpenWrt 25.12.5 R76S microSD layout, native Rockchip
sysupgrade booted but retained the old overlay. A successful boot is not evidence
of a fresh root on that layout. The verified recovery workflow used an external
whole-microSD rewrite and backup restore. This does not establish the same
behavior on eMMC, other boot layouts, or FriendlyWrt.

1. Get independent console and recovery access before any change. Verify the
   running board, boot medium and storage. Quiesce configuration changes, use the
   normal Server Protection rollback if active, and turn Zapret OFF if present.
   Verify management access and a healthy platform firewall.
2. Verify a native OpenWrt configuration backup and a protected Solovey logical
   backup off-device. Save the exact compatible recovery image, Product APK and
   its dependencies. Identify packages by source, target and digest, not just
   the displayed version. The package's [preservation list][keep] names the
   saved installation ID, logical database snapshot and metadata, not the live
   SQLite database, WAL or runtime authority files.
3. Use the board's documented external recovery procedure on the confirmed
   removable medium. Before restoring, verify the image, fresh root/overlay,
   independent management access and absence of Solovey. Do not force image
   compatibility or assume an in-place update leaves a clean overlay.
4. Restore the verified native archive on the fresh root while Solovey is
   absent. Reboot as required by the restored network configuration, then verify
   access and the preserved files before installing the exact APK. Let the
   package-owned lifecycle restore the logical snapshot; check installation
   identity, database health and management access before enabling components.

Do not restore a native archive over a running Solovey installation. Use the
Panel's existing logical backup and restore workflow instead. For FriendlyWrt's
selected external `/opt` deployment, follow the [storage contract][friendlywrt];
native firmware backup/restore is not supported for that deployment.

Keep Zapret OFF unless the [installed platform requirements][zapret] are met.
The broker checks the running firewall independently of firmware recovery.

## Migrating from the retired firewall4 overlay

Use a clean installation of the board's stock firmware and restore Solovey's
logical data. This is not an in-place firewall4 package downgrade.

1. On the old installation, turn Zapret OFF and verify that its grants, queue
   and retained guard are gone. Export and verify a logical Solovey backup
   off-device. Keep the previous image and compatible recovery packages for
   recovery, not as dependencies of the new installation.
2. Install the exact official image using independent recovery access. Keep
   the stock firewall enabled. Do not carry over the former coexistence opt-in,
   patched package, runtime files or whole overlay. Where the factory root is
   too small, use the distribution's supported extroot on verified removable
   storage. Confirm it is mounted after reboot before installing Solovey.
3. Install the verified Solovey package for the target and the original
   dependencies matching the running kernel ABI. Rehearse and apply the
   logical backup in Panel, then sign in with the restored credentials and
   verify the restored data. Keep the component OFF until the live host and
   the intended bindings pass [the stock admission checks][zapret].

The earlier [overlay source and proof instructions][historical] are retained
at their historical revision for recovery and evidence only.

[keep]: ../deploy/openwrt/solovey-ui.keep
[friendlywrt]: ../deploy/friendlywrt/README.md
[zapret]: zapret-installed.md
[historical]: https://github.com/AviaryDevs/solovey-ui/blob/2248d9d6bfe33e8a40f1fabd29bb75a49905e3c3/deploy/openwrt/overlays/firewall4/README.md
