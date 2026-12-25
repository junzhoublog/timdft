import importlib.util
import re
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
VALIDATOR = ROOT / "scripts" / "validate_config.py"
SPEC = importlib.util.spec_from_file_location("netcfg_validate", VALIDATOR)
netcfg = importlib.util.module_from_spec(SPEC)
assert SPEC and SPEC.loader
SPEC.loader.exec_module(netcfg)


def run_cli(text, vendor=None):
    cmd = [sys.executable, "-B", str(VALIDATOR), "--stdin"]
    if vendor:
        cmd += ["--vendor", vendor]
    return subprocess.run(cmd, input=text, text=True, capture_output=True, encoding="utf-8", timeout=10)


def messages(findings):
    return "\n".join(message for _, message in findings)


def code_blocks(text):
    return re.findall(r"```[^\n]*\n(.*?)```", text, re.S)


def command_lines(text):
    blocks = "\n".join(code_blocks(text))
    return "\n".join(line for line in blocks.splitlines() if not line.strip().startswith(("#", "!")))


class SevenVendorGoldenCases(unittest.TestCase):
    def test_huawei(self):
        config = """system-view
acl 3001
 rule permit ip
interface GigabitEthernet0/0/1
 undo shutdown
 traffic-filter inbound acl 3001
"""
        vendor, findings = netcfg.validate(config)
        self.assertEqual("huawei", vendor)
        self.assertNotIn("CRITICAL", dict(findings).keys())
        self.assertNotIn("inbound", messages(findings))

    def test_h3c(self):
        config = """system-view
user-interface vty 0 4
 authentication-mode scheme
 protocol inbound ssh
"""
        vendor, findings = netcfg.validate(config)
        self.assertEqual("h3c", vendor)
        self.assertEqual([], findings)

    def test_ruijie(self):
        config = """configure terminal
interface AggregatePort 1
 no shutdown
"""
        vendor, findings = netcfg.validate(config)
        self.assertEqual("ruijie", vendor)
        self.assertEqual([], findings)

    def test_zte(self):
        config = """configure terminal
system-user
 user-name admin
  password <用户提供>
ipv4-access-list MGMT
syslog-server host 192.0.2.10
""" + "\n".join("! golden filler" for _ in range(31))
        vendor, findings = netcfg.validate(config)
        self.assertEqual("zte", vendor)
        self.assertNotIn("缺少Syslog日志主机", messages(findings))
        self.assertNotIn("CRITICAL", dict(findings).keys())

    def test_maipu(self):
        config = """configure terminal
user admin password 0 <用户提供>
ip ssh server
line vty 0 15
 login local
"""
        vendor, findings = netcfg.validate(config)
        self.assertEqual("maipu", vendor)
        self.assertEqual([], findings)

    def test_tplink(self):
        config = "TP-LINK TL-SG3428\nWeb 管理\n"
        vendor, findings = netcfg.validate(config)
        self.assertEqual("tplink", vendor)
        self.assertEqual([], findings)

    def test_telecom_overlay(self):
        skill = (ROOT / "SKILL.md").read_text(encoding="utf-8")
        olt = (ROOT / "references" / "examples" / "telecom-olt.md").read_text(encoding="utf-8")
        bras = (ROOT / "references" / "examples" / "telecom-bras.md").read_text(encoding="utf-8")
        self.assertIn("电信专属", skill)
        self.assertIn("华为", olt)
        self.assertIn("中兴", olt)
        self.assertIn("ME60", bras)
        # 电信规范叠加在底层厂商之上；预检必须使用实际底层厂商。
        vendor, findings = netcfg.validate("system-view\ntraffic table ip index 500 cir off\n", "huawei")
        self.assertEqual("huawei", vendor)
        self.assertEqual([], findings)


class ValidatorRegressionCases(unittest.TestCase):
    def test_invalid_ip_is_critical(self):
        result = run_cli("interface GigabitEthernet0/0/1\n ip address 999.1.1.1 255.255.255.0\n", "huawei")
        self.assertEqual(1, result.returncode, result.stdout + result.stderr)
        self.assertIn("无效", result.stdout)
        self.assertNotIn("预检通过", result.stdout)

    def test_unknown_explicit_vendor_is_rejected(self):
        result = run_cli("vlan 10\nexit\n", "typo")
        self.assertEqual(2, result.returncode, result.stdout + result.stderr)

    def test_unknown_auto_vendor_is_rejected(self):
        result = run_cli("vlan 10\nexit\n")
        self.assertEqual(2, result.returncode, result.stdout + result.stderr)
        self.assertNotIn("预检通过", result.stdout)

    def test_undo_and_no_shutdown_are_not_dangerous(self):
        for vendor, command in [("huawei", "undo shutdown"), ("h3c", "undo shutdown"), ("ruijie", "no shutdown")]:
            with self.subTest(vendor=vendor):
                _, findings = netcfg.validate("interface Ethernet0/0/1\n " + command + "\n", vendor)
                self.assertNotIn("CRITICAL", dict(findings).keys())

    def test_comment_does_not_trigger_dangerous_command(self):
        _, findings = netcfg.validate("# reboot 仅表示历史示例注释\n", "huawei")
        self.assertEqual([], findings)

    def test_real_shutdown_is_critical(self):
        _, findings = netcfg.validate("interface Ethernet0/0/1\n shutdown\n", "huawei")
        self.assertIn("CRITICAL", dict(findings).keys())

    def test_shared_vendor_signatures_fail_closed(self):
        config = """configure terminal
interface gigabitethernet 0
 switchport mode access
write
"""
        self.assertEqual("unknown", netcfg.detect_vendor(config))

    def test_zte_ssh_with_verification_comments(self):
        config = """configure terminal
system-user
 user-name admin
ssh server enable
! 验证：show ssh / show users
"""
        self.assertEqual("zte", netcfg.detect_vendor(config))

    def test_comment_does_not_trigger_security_finding(self):
        _, findings = netcfg.validate("# snmp-agent community read public\n", "huawei")
        self.assertEqual([], findings)

    def test_zte_comment_does_not_satisfy_hygiene(self):
        config = "! syslog-server host 192.0.2.10\n" + "\n".join("! golden filler" for _ in range(31))
        _, findings = netcfg.validate(config, "zte")
        self.assertIn("缺少Syslog日志主机", messages(findings))

    def test_huawei_http_acl_undefined_is_reported(self):
        _, findings = netcfg.validate("acl 2001\nhttp acl 9999\n", "huawei")
        self.assertIn("9999", messages(findings))

    def test_invalid_three_digit_prefix_is_critical(self):
        result = run_cli("interface GigabitEthernet0/0/1\n ip address 192.0.2.1 100\n", "huawei")
        self.assertEqual(1, result.returncode, result.stdout + result.stderr)
        self.assertIn("无效", result.stdout)

    def test_disable_telnet_is_not_reported_as_enabled(self):
        for vendor, command in [("h3c", "undo telnet server enable"), ("ruijie", "no enable service telnet-server")]:
            with self.subTest(vendor=vendor):
                _, findings = netcfg.validate(command + "\n", vendor)
                self.assertNotIn("Telnet服务已开启", messages(findings))

    def test_real_examples_never_return_a_different_vendor(self):
        cases = [
            ("h3c-switch.md", "interface Bridge-Aggregation 1", "h3c"),
            ("h3c-switch.md", "info-center loghost", "unknown"),
            ("ruijie-switch.md", "no enable service telnet-server", "ruijie"),
            ("zte-switch.md", "ntp server", "unknown"),
            ("maipu-router.md", "ospf 1", "unknown"),
        ]
        for name, marker, expected in cases:
            with self.subTest(file=name, marker=marker, expected=expected):
                text = (ROOT / "references" / "examples" / name).read_text(encoding="utf-8")
                matching = [block for block in code_blocks(text) if marker in block]
                self.assertTrue(matching, f"missing golden block: {name} / {marker}")
                self.assertEqual(expected, netcfg.detect_vendor(matching[0]))


class SpecificationConsistencyCases(unittest.TestCase):
    def test_maipu_and_zte_cells_match_verified_manuals(self):
        text = (ROOT / "references" / "syntax-rules.md").read_text(encoding="utf-8")
        rows = {}
        for line in text.splitlines():
            if line.startswith(("| 本地用户", "| VTY/认证", "| 基本 ACL", "| NTP 服务器", "| 时区")):
                cells = [c.strip() for c in line.strip().strip("|").split("|")]
                rows[cells[0]] = cells
        self.assertIn("user", rows["本地用户"][5])
        self.assertNotIn("username", rows["本地用户"][5])
        self.assertIn("system-user", rows["VTY/认证"][4])
        self.assertIn("ipv4-access-list", rows["基本 ACL"][4])
        self.assertIn("priority", rows["NTP 服务器"][4])
        self.assertNotIn("BJ 8 0", rows["时区"][4])
        self.assertIn("interface gpon 0/1", text)

    def test_unverified_commands_are_not_positive_code_blocks(self):
        forbidden = {
            "huawei-router.md": ["ssh server-source all-interface"],
            "huawei-firewall.md": ["ssh server-source all-interface"],
            "huawei-switch.md": ["dhcp snooping user-bind check-item", "info-center format unix", "target-host host-name"],
        }
        for name, commands in forbidden.items():
            text = (ROOT / "references" / "examples" / name).read_text(encoding="utf-8")
            blocks = "\n".join(code_blocks(text))
            for command in commands:
                with self.subTest(file=name, command=command):
                    self.assertNotIn(command, blocks)
            self.assertNotRegex(blocks, r"暂保留|待确认|TODO")

    def test_huawei_olt_uses_manual_traffic_table_form(self):
        text = (ROOT / "references" / "examples" / "huawei-olt.md").read_text(encoding="utf-8")
        commands = command_lines(text)
        self.assertIn("traffic table ip index 6", commands)
        self.assertNotRegex(commands, r"(?m)^\s*traffic-table index 6\s*$")


if __name__ == "__main__":
    unittest.main()
