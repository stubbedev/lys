{
  vmTests,
  lysShell,
  lib,
}: let
  vpn = {
    name = "work";
    protocol = "gp";
    gateway = "vpn.example.com";
    username = "me";
  };
  vpnKeyfile = import ../../shell/nix/vpn-keyfile.nix lib;
  vpnUUID = vpnKeyfile.uuid vpn.name;
  vpnFile = "/etc/NetworkManager/system-connections/${vpnKeyfile.fileName vpn.name}";
  vpnEnv = profile:
    lib.concatStringsSep " " [
      "LYS_VM_VPN_UUID=${vpnKeyfile.uuid profile.name}"
      "LYS_VM_VPN_NAME=${profile.name}"
      "LYS_VM_VPN_GATEWAY=${profile.gateway}"
      "LYS_VM_VPN_PROTOCOL=${profile.protocol}"
      "LYS_VM_VPN_USERNAME=${profile.username}"
    ];
  secrets = "/run/lys-vm-vpn";
  fromFiles = {
    name = "secret";
    protocol = "gp";
    gateway = "secret.example.com";
    username = "secret-user";
  };
  fromFilesFile = "/etc/NetworkManager/system-connections/${vpnKeyfile.fileName fromFiles.name}";
  fromFilesTest = profile: ''
    out = machine.succeed("${vpnEnv profile} ${vmTests}/bin/network.test -test.v -test.count=1 -test.run '^TestVMADeclaredVPNProfileIsOneTheAgentSignsInTo$' 2>&1")
    print(out)
    assert "--- PASS: TestVMADeclaredVPNProfileIsOneTheAgentSignsInTo" in out, "the VPN profile from files did not pass in the VM"
  '';
in {
  name = "the network client joins, refuses and forgets a simulated Wi-Fi network, keeps its password through a proxy change, airplane mode blocks it, and a declared VPN profile, from strings or from files, is one lys-shell signs in to and keeps as edited";
  module = {lib, ...}: {
    imports = [lysShell];
    programs.lys-shell = {
      enable = true;
      settingsApp.enable = false;
      portal.enable = false;
      vpn.profiles = {
        ${vpn.name} = removeAttrs vpn ["name"];
        ${fromFiles.name} = {
          inherit (fromFiles) protocol;
          gatewayFile = "${secrets}/gateway";
          usernameFile = "${secrets}/username";
        };
      };
    };
    systemd.tmpfiles.rules = [
      "d ${secrets} 0700 root root -"
      "f ${secrets}/gateway 0600 root root - ${fromFiles.gateway}"
      "f ${secrets}/username 0600 root root - ${fromFiles.username}"
    ];
    networking.wireless.enable = lib.mkOverride 5 true;
    boot.kernelModules = ["mac80211_hwsim"];
    boot.extraModprobeConfig = "options mac80211_hwsim radios=2";
    services.hostapd = {
      enable = true;
      radios.wlan0 = {
        band = "2g";
        channel = 1;
        networks.wlan0 = {
          ssid = "lys-vm";
          authentication = {
            mode = "wpa2-sha1";
            wpaPassword = "correct horse battery";
          };
        };
      };
    };
    networking.interfaces.wlan0.ipv4.addresses = [
      {
        address = "192.168.77.1";
        prefixLength = 24;
      }
    ];
    networking.firewall.trustedInterfaces = ["wlan0"];
    services.dnsmasq = {
      enable = true;
      resolveLocalQueries = false;
      settings = {
        interface = "wlan0";
        bind-interfaces = true;
        dhcp-range = "192.168.77.10,192.168.77.50,12h";
      };
    };
    networking.networkmanager = {
      enable = true;
      unmanaged = ["wlan0"];
    };
  };
  script = ''
    machine.wait_for_unit("hostapd.service")
    machine.wait_for_unit("dnsmasq.service")
    machine.wait_for_unit("NetworkManager.service")
    machine.wait_until_succeeds("nmcli -t -f DEVICE,STATE device | grep -q '^wlan1:disconnected'")
    out = machine.succeed("${vmTests}/bin/network.test -test.v -test.count=1 -test.run '^TestVM' 2>&1")
    print(out)
    for test in ["TestVMConnectsWithThePasswordAndForgets", "TestVMSaysAWrongPasswordWasRefused", "TestVMAProxySetOnASavedNetworkKeepsItsPassword"]:
        assert f"--- PASS: {test}" in out, f"{test} did not pass in the VM"
    out = machine.succeed("${vmTests}/bin/rfkill.test -test.v -test.count=1 -test.run '^TestVM' 2>&1")
    print(out)
    assert "--- PASS: TestVMAirplaneModeBlocksTheRadiosAndLetsThemGo" in out, "airplane mode did not pass in the VM"
    machine.wait_for_unit("lys-shell-vpn-profiles.service")
    machine.succeed("[ \"$(stat -c '%U %a' ${vpnFile})\" = 'root 600' ]")
    out = machine.succeed("${vpnEnv vpn} ${vmTests}/bin/network.test -test.v -test.count=1 -test.run '^TestVMADeclaredVPNProfileIsOneTheAgentSignsInTo$' 2>&1")
    print(out)
    assert "--- PASS: TestVMADeclaredVPNProfileIsOneTheAgentSignsInTo" in out, "the declared VPN profile did not pass in the VM"
    machine.succeed("nmcli connection modify uuid ${vpnUUID} +vpn.data lys-shell-username=edited")
    machine.succeed("grep -qx 'lys-shell-username=edited' ${vpnFile}")
    machine.succeed("systemctl restart lys-shell-vpn-profiles.service")
    machine.succeed("grep -qx 'lys-shell-username=edited' ${vpnFile}")
    machine.succeed("nmcli -g vpn.data connection show uuid ${vpnUUID} | grep -q 'lys-shell-username = edited'")
    machine.succeed("nmcli connection delete uuid ${vpnUUID}")
    machine.fail("test -e ${vpnFile}")
    machine.succeed("systemctl restart lys-shell-vpn-profiles.service")
    machine.succeed("grep -qx 'lys-shell-username=${vpn.username}' ${vpnFile}")
    out = machine.succeed("${vpnEnv vpn} ${vmTests}/bin/network.test -test.v -test.count=1 -test.run '^TestVMADeclaredVPNProfileIsOneTheAgentSignsInTo$' 2>&1")
    print(out)
    assert "--- PASS: TestVMADeclaredVPNProfileIsOneTheAgentSignsInTo" in out, "the restored VPN profile did not pass in the VM"
    machine.succeed("[ \"$(stat -c '%U %a' ${fromFilesFile})\" = 'root 600' ]")
    ${fromFilesTest fromFiles}
    machine.succeed("echo moved.example.com >${secrets}/gateway")
    machine.succeed("systemctl restart lys-shell-vpn-profiles.service")
    machine.succeed("grep -qx 'gateway=moved.example.com' ${fromFilesFile}")
    ${fromFilesTest (fromFiles // {gateway = "moved.example.com";})}
    machine.succeed("rm ${secrets}/gateway")
    machine.fail("systemctl restart lys-shell-vpn-profiles.service")
    machine.succeed("journalctl -u lys-shell-vpn-profiles.service | grep -qF 'cannot read ${secrets}/gateway'")
    machine.succeed("grep -qx 'gateway=moved.example.com' ${fromFilesFile}")
    machine.succeed("grep -qx 'lys-shell-username=${vpn.username}' ${vpnFile}")
    machine.succeed("echo ${fromFiles.gateway} >${secrets}/gateway")
    machine.succeed("systemctl restart lys-shell-vpn-profiles.service")
    ${fromFilesTest fromFiles}
    machine.succeed("systemctl stop NetworkManager.service")
    out = machine.succeed("LYS_NM_STOPPED=1 ${vmTests}/bin/network.test -test.v -test.count=1 -test.run '^TestVMWithoutNetworkManager$' 2>&1")
    print(out)
    assert "--- PASS: TestVMWithoutNetworkManager" in out, "the missing NetworkManager case did not run"
  '';
}
