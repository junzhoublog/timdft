<div align="center">

  <img src="build/appicon.png" alt="TIMDFT" width="128" height="128" />

  # TIMDFT

  **鐢典俊瑁呯淮鏅鸿兘浜や粯涓庢晠闅滃鐞嗙粓绔?*
  Telecom Installation & Maintenance 路 Delivery & Fault-handling Terminal

  涓€涓覆鍙?SSH/Telnet/Web 浼氳瘽锛屼汉涓?AI 鍏辩敤 鈥斺€?宸﹁竟鐪熺粓绔粰宸ョ▼甯堢湅锛?  鍙宠竟 TeleAgent 缁忕邯寰嬪紩鎿庤繘鍚屼竴浼氳瘽锛屽浠?/ 瀹¤ / 浜旀娉曞叏绋嬪厹搴曘€?
  鍩轰簬 [uniTerm](https://github.com/ys-ll/uniterm)锛圓pache-2.0锛塮ork 鏀归€?路 TeleAgent 鐢熸€佹墽琛岀粓绔?
</div>

---

## TIMDFT 鏄粈涔?
TIMDFT 鏄潰鍚戠數淇¤缁村満鏅殑鏅鸿兘鎵ц缁堢锛氱綉缁滆澶囩殑浜や粯閰嶇疆涓庢晠闅滃鐞嗭紝鐢?AI 鍦ㄧ邯寰嬪紩鎿庣害鏉熶笅浠ｆ墜锛屽伐绋嬪笀鍙仛纭銆?
瑕嗙洊璁惧锛氬崕涓?VRP / H3C Comware / 閿愭嵎 RGOS / 涓叴 / 鎬濈 鐨勪氦鎹㈡満銆佽矾鐢卞櫒銆丱LT銆侀槻鐏锛圕onsole 涓插彛 / Telnet / SSH 鎺ュ叆锛夈€?
鑳藉姏鍒嗗眰锛堢粓绔簳搴?+ 瑁呯淮涓夊垎娉曪級锛?
| 灞?| 鍐呭 | 鍐呭祵褰掑睘 |
|---|---|---|
| **鍏ㄥ崗璁粓绔簳搴?*锛堢户鎵?uniTerm锛?| 涓插彛 / SSH / Telnet / Mosh / Raw TCP銆丼FTP/SCP/FTP銆丷DP/VNC銆?0+ 鏁版嵁搴撱€並8s/瀹瑰櫒锛泋term.js 鐪熺粓绔€佸垎灞忓伐浣滃尯銆丟B 涓插彛缂栫爜锛涘師鐢?WebView2 鍐呭祵娴忚鍣?| 鈥?|
| **瑁呯淮鐭ヨ瘑搴撳眰** | 274 椤典富搴?+ 83 鎵嬪唽 + 375 鍥炬暟鎹紱`survey-delivery-fault-kb` 鎶€鑳斤紙鐢ㄦ硶鎸囧 + build_kb 閲嶅缓/鑴辨晱娴佹按绾匡級 | 鏁版嵁 `backend/kb/kb.go` `kb_data.json`锛涙妧鑳?`skills_seed.go` `all:skills` |
| **鐢熸垚瑙勮寖灞?* | `netcfg-studio` 鎶€鑳斤紙NetCfg Studio V2锛氫竷鍘傚晢脳鍏澶囩被鍨嬶紝鐪熷疄绀轰緥搴撱€佺煡璇嗗簱妫€绱€佸叚灞傞妫€锛涚函鍛戒护銆佹棤鍖呰９銆佷笉缂栭€狅級 | `skills_seed.go` `all:skills` |
| **绾緥鎵ц灞?* | `backend/mcp` 绾緥寮曟搸浠ｇ爜锛坉ry_run/鍥炴樉鏍稿/save 闂搁棬/棣栫櫥澶囦唤/config_diff/瀹¤/gateExec锛? `serial-console-ops` 鎶€鑳斤紙鎿嶄綔瑙勭▼锛氫簲姝ユ硶銆佸洖閫€涓嶇瓑浜庡鍘燂級 | 寮曟搸涓?Go 浠ｇ爜锛堥潪鍐呭祵璧勬簮锛夛紱瑙勭▼ `skills_seed.go` `all:skills` |

> 鎶€鑳?鎻愮ず璇嶆柟娉曡锛岀煡璇嗗簱=鏁版嵁锛岀邯寰嬪紩鎿?鎵ц浠ｇ爜锛涙妧鑳藉紩鐢ㄥ悗涓よ€呰€岄潪澶嶅埗銆備覆鍙?SSH/娴忚鍣ㄥ潎鍙皟鐭ヨ瘑搴擄紙浼氳瘽绫诲瀷鏃犲叧锛夛紱save/read gate 浠呯粓绔被浼氳瘽銆傛嫇鏅哄浘 drawio 鐢?`drawio_seed.go` 鍗曠嫭鍐呭祵锛坰erial 鎶€鑳借嚜甯﹀伐鍏凤級锛屼互 `timdft_topology_*`/`timdft_drawio_*` 宸ュ叿鏆撮湶锛岄潪鎶€鑳芥潯鐩€?
## 绋嬪簭鏋舵瀯

**鎶€鏈爤**锛欸o锛堝悗绔級+ Wails v3锛堟闈㈡鏋讹級+ Vue 3 / TypeScript锛堝墠绔級+ xterm.js锛堢粓绔覆鏌擄級鈥斺€斿崟杩涚▼搴旂敤锛學ebView2 娓叉煋鏈湴鐣岄潰銆?
```
鈹屸攢鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹?鈹?                       TIMDFT.exe                            鈹?鈹?                                                            鈹?鈹? 鈹屸攢鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€ 鍓嶇锛圴ue 3 + Element Plus锛?鈹€鈹€鈹€鈹€鈹€鈹?鈹?鈹? 鈹? xterm.js 鐪熺粓绔?路 鍒嗗睆宸ヤ綔鍖?路 杩炴帴绠＄悊 路 浜や粯宸ヤ綔鍙?   鈹?鈹?鈹? 鈹斺攢鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹攢鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹?鈹?鈹?                              鈹?Wails IPC                     鈹?鈹? 鈹屸攢鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€ 鍚庣锛圙o锛?鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹?鈹?鈹? 鈹?                                                         鈹?鈹?鈹? 鈹? session/     涓插彛(GBK)/SSH/Telnet/Mosh/RDP/VNC 浼氳瘽灞?         鈹?鈹?鈹? 鈹? webviewembed/ 鍘熺敓 WebView2 瀛愮獥鍙ｅ唴宓屾祻瑙堝櫒锛圕DP 鍙┍鍔級   鈹?鈹?鈹? 鈹? cdpbridge/  鍥哄畾 9222 CDP 浠ｇ悊锛堟寜璋冪敤璺敱鐩爣浼氳瘽锛?        鈹?鈹?鈹? 鈹? mcp/        MCP Server锛圚TTP 61207 + Bearer 浠ょ墝锛?    鈹?鈹?鈹? 鈹?     鈹溾攢 netdev.go      鍘傚晢鎻愮ず绗?缈婚〉/闈欓粯瀹屾垚鍒ゅ畾     鈹?鈹?鈹? 鈹?     鈹溾攢 view.go        瑙嗗浘瀵归綈锛堟帰娴?鏀€鍗囷紝瀛楀吀鏃犲叧锛?  鈹?鈹?鈹? 鈹?     鈹溾攢 bridge.go      鍐呴儴 playwright client 鈫?playwright_* 妗ユ帴 鈹?鈹?鈹? 鈹?     鈹斺攢 tools_*.go     绾緥/鐭ヨ瘑搴?鎶€鑳?娴忚鍣?宸ュ叿缁?   鈹?鈹?鈹? 鈹? mcpclient/  鍐呴儴 MCP client锛堝唴缃?Node+npm锛岄娆′娇鐢ㄩ潤榛樻媺鍙?playwright/mcp锛夆攤 鈹?鈹? 鈹? runtime_bundle.go  鍐呭祵 Node+npm 杩愯鏃讹紝棣栧惎閲婃斁+鍚庡彴棰勭儹锛沺laywright/mcp+Chromium 棣栨闈欓粯鎷夊彇 鈹?鈹?鈹? 鈹? discipline/  绾緥寮曟搸锛堣剼鏈В鏋?鍒嗙骇/瀹¤/澶囦唤锛?       鈹?鈹?鈹? 鈹? kb/          瑁呯淮鐭ヨ瘑搴擄紙鎼滅储/涓夊簱妫€绱級               鈹?鈹?鈹? 鈹? store/       鎸佷箙鍖栵紙璁剧疆/杩炴帴/鎶€鑳?瀹¤锛?              鈹?鈹?鈹? 鈹斺攢鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹?鈹?鈹斺攢鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹€鈹?        鈹?                                   鈹?   涓插彛绾?SSH/Telnet                  TeleAgent 绛?AI 瀹㈡埛绔?   锛堝伐绋嬪笀鐨勫弻鎵嬶級                    锛堢粡 MCP 璋?25+ 宸ュ叿锛?```

**鏁版嵁鍙屽眰鏋舵瀯**锛堢煡璇嗗簱涓庢妧鑳斤級锛歚embed.FS` 鍐呭祵鍩虹嚎闅?exe 鍒嗗彂 鈫?棣栧惎閲婃斁鍒?`%APPDATA%\TIMDFT\kb\`锛堟妧鑳借杩?`skills/.system/`锛夆啋 涔嬪悗**纾佺洏鐗堜紭鍏?*鈥斺€斿閮ㄨ惤鏂?JSON 鍗崇敓鏁堬紝鍏嶉噸缂栬瘧銆?
**MCP 宸ュ叿闈?*锛?5+锛夛細

| 缁?| 宸ュ叿 | 鑱岃矗 |
|---|---|---|
| 杩炴帴/鎵ц | `list_connections` `list_sessions` `connect` `uniterm_exec` | 浼氳瘽涓庡懡浠ゆ墽琛岋紙 netdev 瀹屾垚鍒ゅ畾锛?|
| 瑁呯淮绾緥 | `timdft_script` `timdft_backup` `timdft_config_diff` `timdft_audit` `timdft_save_gate` | dry_run 鑴氭湰 / 棣栫櫥澶囦唤 / 鍏ㄩ噺閰嶇疆姣斿 / 瀹¤ / save 闂搁棬 |
| 鐭ヨ瘑搴?| `timdft_kb_search` `kb_show` `kb_query` `kb_docs` `kb_images` | 涓诲簱 + 83 鎵嬪唽 + 375 鍥?涓夊簱妫€绱?|
| 鎶€鑳?| `timdft_skill_list` `timdft_skill_read` | 璋冮槄鍐呯疆瑁呯淮鎶€鑳界粏鍒?|
| 鏂囦欢 | `list_remote_dir` `download` `upload` | SFTP/SCP 浼犺緭 |
| 娴忚鍣?| `browser_open` `browser_snapshot` `browser_click` `browser_fill` `browser_press` `browser_screenshot` | 鍐呭祵 WebView2 璁惧 Web UI 椹卞姩锛圕DP锛夛紱select 鏀寔鎸夋樉绀烘枃鏈€夊€?|
| 鍏ㄩ噺 Playwright | `playwright_*`锛堟ˉ鎺ュ唴閮?client锛?| 瀵艰埅/鐐瑰嚮/濉〃/evaluate/缃戠粶/鎺у埗鍙扮瓑鍏ㄩ噺 Playwright 宸ュ叿锛屽唴澶?AI 鍚屾簮 |
| Wireshark 鎶撳寘鍒嗘瀽 | `wireshark_*`锛堥粯璁?12 宸ュ叿锛?| 瀹夎妫€娴嬨€侀暅鍍?TAP 鎺ョ嚎寮曞銆佸疄鏃舵姄鍖呫€乸cap/pcapng 缁熻涓庡崗璁?閿欒鍒嗘瀽锛涘唴澶?AI 鍚屾簮锛屾棤闇€ Python |
| 鎷撴墤 | `timdft_topology*` `timdft_drawio*` | Draw.io 鎷撴墤鐢熸垚/缂栬緫/瀵煎嚭 |

## 浜や粯鑳藉姏锛欰I 鏀归厤缃紝绾緥鍏滃簳

- **鍙鍛戒护瑙嗗浘鑷姩閲嶈瘯**锛氭寜鍘熸牱鎺㈠彂锛岃璁惧鎷掔粷鍚庤嚜鍔ㄦ崲瑙嗗浘閲嶈瘯涓€娆★紙鐢ㄦ埛瑙嗗浘鈫抈system-view`锛岀郴缁熻鍥锯啋`return`锛屾繁灞傗啋`return` 鍐?`system-view`锛夛紝`display` 绫绘煡璇粠浠讳綍瑙嗗浘閮借兘璺戦€氥€?*鍐欏懡浠ゅ埢鎰忎笉鑷姩閲嶈瘯**锛堥槻鍘傚晢鎶ラ敊璇垽鎶?`undo` 鍙戜袱閬嶏級锛岄厤缃剼鏈渶棣栬鏄惧紡甯?`system-view`锛沗save`/`reboot`/`reload` 鐢辩▼搴忎簨鍓嶅榻愬埌鐢ㄦ埛瑙嗗浘
- **鑴氭湰绾緥寮曟搸**锛坄timdft_script`锛夛細NetCfg 鍙ｅ緞鑴氭湰锛宍dry_run` 榛樿寮€锛堝厛鍑烘墽琛岃鍒掞級銆乣#`/`!` 娉ㄩ噴璺宠繃銆佸崟鐙?`y` 纭琛屻€?*閫愯涓嬪彂鏍稿鍥炴樉銆佸巶鍟嗘姤閿欏嵆鍋?*锛岃繑鍥炲凡鎵ц/澶辫触/鍓╀綑娓呭崟
- **椋庨櫓鍒嗙骇闂搁棬**锛歳eboot / reset saved-configuration / delete /unreserved / erase / format 绛夐珮鍗卞懡浠ゅ己鍒跺脊绐楃‘璁わ紱save 绛夊啓绾у懡浠よ蛋鍐欏鎵光€斺€斿鎵圭瓥鐣ュ洓妗ｅ彲璋冿紙鍏ㄩ儴纭/鍐欑‘璁?楂樺嵄纭/鍏嶇‘璁わ級
- **save 闂搁棬**锛坄timdft_save_gate`锛夛細save 姘镐笉娣峰叆鎵归噺鑴氭湰锛屽崟鐙‘璁や笅鍙戯紱璁惧 Y/N 浜屾鎻愰棶姣绾ц嚜鍔ㄥ簲绛?- **棣栫櫥鑷姩澶囦唤**锛氫覆鍙?Telnet 浼氳瘽棣栨鎵ц鍛戒护鍓嶈嚜鍔ㄩ噰闆?`display current-configuration` 钀界洏 `backups/`锛屾敼鍧忎簡闅忔椂鍥炴函
- **鍏ㄩ噺閰嶇疆姣斿**锛坄timdft_config_diff`锛夛細鍙紶 `session_id` 鍗虫妸**棣栫櫥鍩虹嚎**涓?*褰撳墠杩愯閰嶇疆**閫愯姣斿锛岃繑鍥炴瘡鏉″樊寮傜殑鎵€灞為厤缃涓庡師濮嬭鍙枫€傛寜鍒嗛殧绗︿笌缂╄繘鍒囧潡锛堟棤鍘傚晢璇嶅吀锛孋omware/VRP/IOS 閫氱敤锛夛紝閲囬泦鏃剁偣鏍囪锛堢増鏈í骞呫€乣Last configuration updated at`銆乣Current configuration : N bytes`锛夐粯璁ゅ墧闄ゅ苟鎶ュ憡锛岄伩鍏嶆瘡娆℃瘮瀵归兘鍋囨姤銆?*鍙锛屼笉鍙戝啓鍛戒护銆佷笉鐢熸垚鍥炴粴鑴氭湰**鈥斺€旀仮澶嶄粛璧颁簲姝ユ硶鍗曠嫭纭銆傚洖閫€鍓嶇敤瀹冨彇鍘熷€硷紝鍥為€€鍚庣敤瀹冪‘璁ら浂宸紓
- **鎸夋棩鎿嶄綔瀹¤**锛歚operations-YYYYMMDD.log` 涓枃鎿嶄綔鏃ュ織锛屾瘡鏉″懡浠ょ暀鐥曪紙鏃堕棿/宸ュ叿/鎽樿/鎴愯触锛?- **鍘傚晢 CLI 娣卞害閫傞厤**锛氬崕涓?H3C/閿愭嵎鎻愮ず绗﹁瘑鍒€佸懡浠ゅ畬鎴愬垽瀹氾紙闈欓粯+鎻愮ず绗﹀弻鏉′欢锛夈€乣---- More ----` 澶氶〉杈撳嚭鑷姩缈婚〉銆乣Error: Unrecognized command` 鍥炴樉鏍￠獙

**鏍囧噯宸ヤ綔娴侊紙浜旀娉曪級**锛歚timdft_script` dry_run 鍑鸿鍒?鈫?閫愯鎵ц鏍稿 鈫?`timdft_config_diff` 鍏ㄩ噺姣斿楠岃瘉 鈫?`timdft_save_gate` 鍗曠嫭淇濆瓨 鈫?瀹¤/澶囦唤鍙洖婧€?
> **鍥為€€涓嶇瓑浜庡鍘?*锛歚undo <key>` 鍒犵殑鏄€屽綋鍓嶅€笺€嶈€岄潪銆屾湰娆℃柊澧炵殑鍊笺€嶏紝鍘熷€煎瓨鍦ㄦ椂浼氳繛鍘熸湁閰嶇疆涓€璧峰垹鎺夛紝鑰屾敼鍔ㄦ鐨勫洖璇荤湅璧锋潵瀹屽叏骞插噣锛堢湡鏈哄疄娴嬭俯杩囷級銆傚洖閫€鍓嶅厛鍙栧師鍊笺€佸師鍊煎瓨鍦ㄥ氨鏄惧紡鍐欏洖锛屽洖閫€鍚庝互**鍏ㄩ噺闆跺樊寮?*涓哄鍘熷垽鎹€?
## 鏁呴殰澶勭悊鑳藉姏锛氱煡璇嗗簱 + 缁堢鑱斿姩

- **鍐呭祵瑁呯淮鐭ヨ瘑搴?*锛?74 椤典富搴擄級锛氬洓宸濈數淇¤缁?鏀夸紒鏉＄嚎瀹炴垬鐭ヨ瘑缁撴瀯鍖栧叆搴撯€斺€斿畨鍏ㄥぇ鑴戦儴缃诧紙浜屽眰/涓夊眰/鏃佽矾锛夈€丗TTR-B/鏃犵嚎 AC+AP銆佽棰戠洃鎺у嫎鏌ャ€佸眬鍩熺綉璁捐閫夊瀷锛堝甫鏈洪噺/甯﹀鍏紡锛夈€佷簩灞傜幆璺?鏂綉鍗￠】/绉佹帴璺敱鍣?NAT 鍥炴祦鎺掗殰銆丼DWAN銆丱TN 涓ょ嚎涓氬姟绛?- **涓夊簱妫€绱?*锛氫富搴撻€熻 + **83 浠介檮浠舵墜鍐屽叏鏂?*锛堥儴缃叉墜鍐?鏁呴殰妗堜緥锛? **375 寮犳埅鍥捐涔夋弿杩?*锛堟嫇鎵戝浘/閰嶇疆鐣岄潰锛変竴娆℃煡鍏?- **鎺掗殰闂幆**锛歚timdft_kb_search` 鎷垮缃楠?鈫?鐭ヨ瘑搴撳懡浠ょ洿鎺ョ粡绾緥寮曟搸涓嬪彂璁惧 鈫?鍥炶楠岃瘉鈥斺€旀煡鍒板嵆淇ソ锛屼笉鐢ㄥ垏绐楀彛鎶勫懡浠?
## 缃戠粶宸ュ叿绠憋紙23 椤瑰姛鑳斤級

宸ュ叿绠辨寜銆岃瘖鏂娴?/ 鏁呴殰妫€娴?/ 閫熷害娴嬭瘯 / 鏃犵嚎鍜岀洃鎺?/ 瀹炵敤宸ュ叿 / 缃戠粶鏈嶅姟銆嶅垎缁勶紝23 椤瑰叏閮ㄦ帴鐪熷疄鍚庣锛屾棤鍗犱綅椤碉細

| 鍒嗙粍 | 鍔熻兘 |
|---|---|
| 璇婃柇妫€娴?| Ping 娴嬭瘯锛堝崟涓?鎸佺画/鎵归噺/缃戞/TCP锛夈€佽矾鐢辫拷韪€佺鍙ｆ壂鎻忋€佷富鏈哄彂鐜般€佺粓绔鍙ｏ紙LLDP/CDP 鎺ュ叆瀹氫綅锛?|
| 鏁呴殰妫€娴?| 鍗曠嫭鐜矾妫€娴嬨€丏HCP 妫€娴嬨€両P 鍐茬獊妫€娴?|
| 閫熷害娴嬭瘯 | 澶栫綉娴嬮€熴€佸唴缃戞祴閫燂紙鍐呯疆 TCP/UDP 寮曟搸 + iPerf3锛夈€佷細璇濇祴璇曪紙骞跺彂 TCP 鍘嬫祴锛?|
| 鏃犵嚎鍜岀洃鎺?| WiFi 鍒嗘瀽銆佹憚鍍忓ご鎵弿锛堝彂鐜?/ 鍘傚晢鎿嶆帶 / 鍦ㄧ嚎棰勮 / 鎵归噺鍗囩骇鍥涢〉绛撅級 |
| 瀹炵敤宸ュ叿 | 瀛愮綉璁＄畻銆両P 淇℃伅妫€娴嬨€丮AC 鍦板潃銆乄iFi 瀵嗙爜銆佽矾鐢辫〃銆佽繛鎺ユ祴璇曘€佹湰鏈鸿缃€佽繍缁寸櫨瀹濈 |
| 缃戠粶鏈嶅姟 | HTTP/FTP/TFTP/Syslog/DHCP/RADIUS 鏈湴鏈嶅姟銆侀槻鐏閰嶇疆 |

瑕佺偣锛?
- **缃戞 Ping**锛氬悗绔苟鍙戜綔涓?`NetopsPingMultiStart/Status/Stop`锛屽疄鏃剁粺璁?+ 1鈥?55 涓绘満鍦板浘锛堢豢鍦ㄧ嚎/绾㈢绾?鐏板緟娴嬶級锛屾敮鎸佸仠姝笌瀵煎嚭銆?- **鎽勫儚澶村洓椤电**锛氭壂鎻忓彂鐜帮紙缁勬挱/蹇€?娣卞害鎸囩汗銆佸搧鐗屽垎甯冦€佽澶囪鎯咃級锛涘巶鍟嗘搷鎺э紙ONVIF 鍙鎺㈡祴鍘傚晢/鍨嬪彿/鍥轰欢锛屼慨鏀瑰瘑鐮侀渶鍕鹃€夋巿鏉冨苟浜屾纭锛夛紱鍦ㄧ嚎棰勮锛圧TSP 鍦板潃鐢熸垚銆丣PEG 蹇収銆?5s 鑷姩鍒锋柊锛夛紱鎵归噺鍗囩骇锛堢伆搴﹂鍙?鈫?闃熷垪涓茶銆佸け璐ュ嵆鍋溿€佸鍑烘姤鍛婏級銆?*鍐欐搷浣滈粯璁ら婕旓紙dry-run锛夛紝蹇呴』鏄惧紡鎺堟潈鎵嶆墽琛岋紱鍑瘉浠呭唴瀛樹娇鐢紝鏃ュ織鑴辨晱銆?*
- **鍘傚晢 CLI 閫傞厤淇**锛歋SH 鍒板崕涓?MA5680T 绛?OLT 鏃朵笉鍐嶆敹鍒?`echo __UT_鈥 鍥炴墽锛堟鍓嶆姤 `% Too many parameters`锛夆€斺€旀彁绀虹鏈瘑鍒殑浼氳瘽涓€寰嬭蛋鏃犲洖鎵ч潤榛樺垽瀹氾紱鏄庣‘ POSIX/Windows 鎻愮ず绗︽墠淇濈暀 echo 鍥炴墽銆?- **涓婚涓庝氦浜掍慨澶?*锛氱粓绔鍙ｃ€佺幆璺娴嬨€丏HCP 妫€娴嬨€両P 鍐茬獊妫€娴嬪洓涓〉闈㈣窡闅忕郴缁熸祬鑹蹭富棰橈紱璁剧疆閲岀殑銆屽缓璁脊绐椼€嶅紑鍏冲凡鐪熸鐢熸晥锛堝脊绐楀叧闂笉鍐嶅嚭涓嬫媺锛岃鍐呯伆瀛楃嫭绔嬪彲鎺э級銆?
鍔熻兘瀵硅处涓庨€嗗悜渚濇嵁瑙?`reverse-network-toolkit/AUDIT-23.md` 鍙婂悇涓撻」 `REPORT-*.md`銆?
## AI 鎺ュ叆锛氬唴缃?+ MCP 鍙岄€氶亾

- **鍐呯疆 AI 闈㈡澘**锛歍IMDFT 鑷甫 AI Agent锛岃缁存妧鑳戒綔涓虹郴缁熸彁绀鸿瘝鑷姩鐢熸晥锛屽崟鏈哄紑绠卞嵆鐢?- **鐙珛 Wireshark MCP 杩涚▼**锛歚status / capture_guide / list_interfaces / capture_live / analyze_pcap / get_packet_statistics / io_stat / conversation_stats / extract_fields / analyze_protocols / analyze_errors / get_protocols` 鐢卞崟鐙?`wireshark-mcp.exe` 浠?stdio 鎻愪緵锛屾棤闇€ Python銆傚唴缃?AI 浣跨敤 `mcp__wireshark__*`锛屽鎺ユ櫤鑳戒綋缁忔ˉ鎺ヤ娇鐢?`wireshark_*`銆傚畨瑁呮彁绀轰粎鍦ㄨ缃啋MCP 鎴?AI 瀹為檯璋冪敤鎶撳寘/鍒嗘瀽涓斾緷璧栫己澶辨椂鏄剧ず锛涘疄鏃舵姄鍖呭厛寮曞鐢ㄦ埛鎺ヤ氦鎹㈡満闀滃儚鐩殑绔彛鎴栦互澶綉 TAP銆侀€夋嫨缃戝崱骞跺鐜版晠闅溿€?- **MCP Server**锛?5+ 宸ュ叿锛夛細杩炴帴/鎵ц/鏂囦欢 + 瑁呯淮绾緥 5 宸ュ叿锛坰cript/backup/config_diff/audit/save_gate锛? 鐭ヨ瘑搴?5 宸ュ叿锛坰earch/show/query/docs/images锛? 鎶€鑳借鍙?2 宸ュ叿鈥斺€擳eleAgent 绛?AI 瀹㈡埛绔粡 HTTP 61207 + Bearer 浠ょ墝鎺ュ叆锛屽嚟鎹笉鍑哄簲鐢紱`initialize` 鎻℃墜鍗抽€氳繃 `instructions` 鑷姩涓嬪彂浜旀娉曘€佸洖閫€鍙栧師鍊笺€佸嵄闄╃‘璁や笌鍘傚晢鎺у埗鍙板垽瀹氳鍒欙紝澶栨帴鏅鸿兘浣撲笌鍐呯疆 AI 绾緥涓€鑷达紝鏃犻渶鍏堣鎶€鑳芥枃浠讹紙缁嗗垯鍏ㄦ枃浠嶅彲鐢?`timdft_skill_read` 璋冮槄锛?- **涓€閿鎺?*锛氱敓鎴愪护鐗屽脊绐楀唴缃?TeleAgent / Claude Code / Codex 绛夊鎴风閰嶇疆妯℃澘锛屽鍒剁矘璐村嵆鎺ュ叆

## 娴忚鍣ㄨ嚜鍔ㄥ寲涓庣绾?Playwright 杩愯鏃讹紙v1.5.18锛?
- **娴忚鍣ㄨ繛鎺ョ被鍨?*锛氭柊寤鸿繛鎺?鈫?缁堢 鈫?娴忚鍣紝璁惧 Web UI 鍦?*鍘熺敓 WebView2 瀛愮獥鍙?*鍐呭祵鏍囩鎵撳紑锛堜笌涓插彛/SSH 骞跺垪锛夛紝鍦板潃鏍忓彲鏀广€佹敮鎸佽嚜绛捐瘉涔︺€佸彲鍒囩嫭绔嬬獥鍙ｃ€?- **AI 鍏ㄩ噺椹卞姩**锛歚browser_snapshot/click/fill/press/open/screenshot` + 妗ユ帴 `playwright_*`锛堝叏閲?Playwright锛氬鑸?鐐瑰嚮/濉〃/evaluate/缃戠粶/鎺у埗鍙?澶氭爣绛撅級銆傚唴缃?AI 缁?`mcp__playwright__*`銆佸鎺ユ櫤鑳戒綋缁?`playwright_*`锛?*鍚屼竴濂楀簳灞傝兘鍔?*銆?- **澶氬唴宓屼細璇?*锛歜rowser 宸ュ叿姣忔璋冪敤鎸夎В鏋愬埌鐨勪細璇濋噸瀹氬悜 CDP 浠ｇ悊锛坄BrowserFocus`锛夛紝澶氫釜鍐呭祵娴忚鍣ㄤ笉鍐嶄覆鍙帮紱`browser_fill` 鐨?select 鏀寔鎸?option 鏄剧ず鏂囨湰閫夊€笺€?- **绂荤嚎杩愯鏃讹紙Node锛? 棣栨浣跨敤闈欓粯鎷夊彇**锛氬畨瑁呭寘鍐呭祵 **Node.exe + npm**锛堢绾垮彲鐢紝棣栧惎閲婃斁鍒版暟鎹洰褰?`runtime/`锛屽悗鍙伴鐑級锛沗@playwright/mcp`锛堝惈 playwright/playwright-core 绋冲畾 1.66.1锛変笌 **Chromium 鍐呮牳**棣栨浣跨敤鏃剁敱鍐呯疆 node/npm **鍚庡彴闈欓粯涓嬭浇锛屼笉鎻愮ず鐢ㄦ埛**锛坄runtime/playwright-mcp`銆乣runtime/ms-playwright`锛夛紱MCP 宸ュ叿鍏堣繛涓婏紝Chromium 澶у寘缁х画鍚庡彴涓嬭浇銆?- **缂轰緷璧栧彲瑙佸寲**锛氭祻瑙堝櫒鏍囩 + 璁剧疆鈫扢CP + AI 渚ф爮鏄剧ず缂哄け妯箙锛圢ode銆乄ebView2 Runtime 绛夛級+ 鍒嗙被瀹夎閾炬帴 + 閲嶆锛沗@playwright/mcp` 涓?Chromium 宸叉敼鍚庡彴闈欓粯鎷夊彇銆佷笉鍐嶆彁绀猴紱鍚姩鍓?WebView2 棰勬锛堟敞鍐岃〃缂哄け鏃跺洖閫€娴忚鍣ㄥ瓨鍦級锛岀己澶卞脊鏄庣‘鎻愮ず鑰岄潪鎸傝捣锛沬nstaller 鑷姩琛?WebView2锛堝湪绾?bootstrapper锛夈€?- **寮瑰眰涓嶉伄鎸?*锛氫富鐣岄潰鑿滃崟/瀵硅瘽妗嗘墦寮€鏃舵祻瑙堝櫒鍖烘樉绀?*鍐荤粨蹇収**锛堝唴瀹逛粛鍙锛夈€佸師鐢熷瓙绐楀彛闅愯棌锛屽叧闂悗鎭㈠瀹炴椂锛涘揩鐓?BMP 鎻愰€?+ 鎵弿鑺傛祦 + 蹇収闃叉姈锛屾棤闂笉寤惰繜銆?
## 鍐呯疆瑁呯淮鎶€鑳?
闅忓寘鍒嗗彂涓変釜绯荤粺鎶€鑳斤紙鍐呯疆 AI 鑷姩鍔犺浇锛屽閮?Agent 缁?`timdft_skill_list` / `timdft_skill_read` 鎸夐渶璋冮槄锛夛細

| 鎶€鑳?| 鐢ㄩ€?|
|---|---|
| **netcfg-studio** | NetCfg Studio V2 閰嶇疆鑴氭湰鐢熸垚瑙勮寖锛堝崕涓?H3C/閿愭嵎/涓叴/杩堟櫘/TP-Link/鐢典俊涓撳睘锛涗氦鎹㈡満/璺敱鍣?闃茬伀澧?WLAN/OLT/BRAS-SR锛?|
| **serial-console-ops** | 涓插彛杩愮淮绾緥锛堜簲姝ユ硶銆佸洖鏄炬牳瀵广€佸叏閲忔瘮瀵逛笌鍥為€€鍙栧師鍊笺€佸浠界炕椤靛疄娴嬬粡楠岋級 |
| **survey-delivery-fault-kb** | 瑁呯淮鐭ヨ瘑搴撲娇鐢ㄤ笌鏁版嵁閲嶅缓娴佺▼ |

## 鐭ヨ瘑搴撴洿鏂伴摼璺?
璇泙婧愬ご 鈫?瀹氭椂澧為噺鎶撳彇 鈫?涓€閿剼鏈?`update_kb.ps1` 妫€娴嬪彉鏇磋嚜鍔ㄩ噸缂栬瘧 鈫?鏂?exe 鍗虫柊鐭ヨ瘑搴擄紙鏁版嵁鍙屽眰鏋舵瀯锛氬唴宓屽熀绾?+ 纾佺洏浼樺厛灞傦級銆?
## 涓庝笂娓?uniTerm 鐨勫樊寮?
| 鏂归潰 | uniTerm 涓婃父 | TIMDFT |
|---|---|---|
| 瀹氫綅 | 閫氱敤涓€绔欏紡缁堢 | 鐢典俊瑁呯淮鏅鸿兘浜や粯涓庢晠闅滃鐞嗙粓绔?|
| 鍛戒护椋庨櫓鍒嗙骇 | Linux Shell 瀵煎悜 | 缃戠粶璁惧鍛戒护鍒嗙骇 + 瑙嗗浘瀵归綈 |
| 瑁呯淮鐭ヨ瘑搴?| 鏃?| 274 椤典富搴?+ 83 鎵嬪唽 + 375 鍥撅紝MCP 妫€绱?|
| 閰嶇疆绾緥 | 鏃?| dry_run/鍥炴樉鏍稿/save 闂搁棬/棣栫櫥澶囦唤/瀹¤鏃ュ織 |
| 璁惧 Web 閰嶇疆 | 鏃?| 鍘熺敓 WebView2 鍐呭祵 + 鍏ㄩ噺 Playwright + 鍐呯疆 Node锛宲laywright/mcp+Chromium 棣栨闈欓粯鎷夊彇 |
| 鐣岄潰璇█ | 11 绉?| 绠€浣撲腑鏂?+ English |
| 涓婚 | 3 绉?| 4 绉嶏紙鍚數淇＄孩鍝佺墝涓婚锛?|

## 鐪熸満楠岃瘉璁板綍

鍗庝负 Eudemon1000E-C1 闃茬伀澧欙紙COM4 涓插彛锛夊叏閾捐矾瀹炴祴锛氳鍥惧榻愶紙鐢ㄦ埛/绯荤粺/鎺ュ彛/policy 娣卞眰瑙嗗浘浜掑垏锛夆湏 澶氶〉鑷姩缈婚〉 鉁?reboot 楂樺嵄鎷︽埅 鉁?dry_run 璁″垝 鈫?閫愯鎵ц 鈫?鍥炶 鈫?save 闂搁棬锛圷/N 姣搴旂瓟锛夆湏 棣栫櫥澶囦唤钀界洏 鉁?瀹¤鏃ュ織杩藉姞 鉁撱€?
## 涓嬭浇涓庡彂甯?
褰撳墠鍙戝竷鐗堟湰 **v1.5.28**锛圼Release 椤甸潰](https://github.com/junzhoublog/timdft/releases/tag/v1.5.28)锛夛細

| 浜х墿 | 璇存槑 | 涓嬭浇 |
|---|---|---|
| `TIMDFT.exe` | UPX 鍘嬬缉缁胯壊鐗堬紙58.5 MB锛?| [涓嬭浇](https://github.com/junzhoublog/timdft/releases/download/v1.5.28/TIMDFT.exe) |
| `TIMDFT-amd64-installer.exe` | NSIS 瀹夎鍖咃紙57.9 MB锛岃嚜鍔ㄨˉ WebView2锛?| [涓嬭浇](https://github.com/junzhoublog/timdft/releases/download/v1.5.28/TIMDFT-amd64-installer.exe) |

鏈湴澶嶇幇鎵撳寘锛歚build-local.ps1 -Target all` 浜у嚭 exe 涓庡畨瑁呭寘鍚庯紝鍐嶇敤 `upx -9` 鍘嬬缉涓荤▼搴忓苟浠?`-Target installer` 閲嶆墦瀹夎鍖呭嵆鍙紱鏍￠獙鍊硷紙SHA256锛夐殢姣忔浜や粯鍦?CHANGELOG 璁板綍銆?
## 浠庢簮鐮佹瀯寤?
渚濊禆锛欸o 1.26+銆丯ode.js 20+銆亀ails3 CLI v3.1.0

```bash
cd frontend && npm install && cd ..
wails3 build
```

Windows 浜х墿鍦?`bin/TIMDFT.exe`锛涚煡璇嗗簱/鎶€鑳芥暟鎹洿鏂拌 `update_kb.ps1`銆?
**宸ヤ綔鍖烘湰鍦版瀯寤哄叆鍙?*锛歚build-local.ps1` 鍥哄畾浣跨敤 `.temp/build-tools` 涓殑 Go 1.26.12銆乄ails3 3.1.0銆丯SIS 3.13 鍙婃湰鍦扮紦瀛橈紝涓嶄緷璧栧叏灞€鐜锛屼篃涓嶄細鑷姩涓嬭浇宸ュ叿銆傛柊浠诲姟鍙洿鎺ヨ皟鐢細

```powershell
# 鑷鏈湴宸ュ叿閾撅紝涓嶆墽琛屾瀯寤?powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Check
# 鍙瀯寤轰富绋嬪簭 EXE
powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target exe
# 浣跨敤鐜版湁 EXE 鍒朵綔瀹夎鍖?powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target installer
# 瀹屾暣鏋勫缓 EXE + 瀹夎鍖咃紙榛樿锛?powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target all
```

鐗堟湰榛樿璇诲彇 `build/windows/info.json`锛屼篃鍙€氳繃 `-Version 1.5.19` 鎸囧畾銆傚伐鍏烽摼鑻ヨ娓呯悊锛岃剼鏈細鍒楀嚭缂哄け璺緞骞跺仠姝紝闇€閲嶆柊鍑嗗鍚庡啀鏋勫缓銆?
**鍙戝竷鎵撳寘**锛坄package.ps1 <鐗堟湰>`锛夛細鏋勫缓 鈫?瑁呴厤鍐呭祵绂荤嚎 **Node.exe + npm** 鈫?UPX 鈫?NSIS installer锛堣嚜鍔ㄨˉ WebView2锛夈€俙@playwright/mcp` 涓?Chromium 涓嶆墦鍖咃紝棣栨浣跨敤鏃跺悗鍙伴潤榛樻媺鍙栥€?*鏈€缁堢敤鎴锋満鍣ㄤ笉闇€瑁?Node/Playwright**锛沇ebView2 Runtime 鐢卞畨瑁呭寘琛ラ綈銆?
**榛樿閰嶇疆锛坴1.5.18锛?*锛氭爣绛惧叧闂寜閽粯璁ゅ彸渚э紱缁堢閫変腑澶嶅埗銆佸彸閿矘璐淬€佷腑閿彍鍗曘€佸琛岀矘璐寸‘璁ゃ€侀€愯鎵ц銆丆trl+婊氳疆缂╂斁寮€鍚紱鏈€澶у巻鍙茶鏁?10000锛汳CP 榛樿鍓嶅彴鎵ц锛汚I 杞啓榛樿鍏炽€傚凡鏈夌敤鎴烽厤缃笉鍙楀奖鍝嶃€?
## 鑷磋阿涓庡紑婧愬０鏄?
- 鏈」鐩?fork 鑷?[ys-ll/uniterm](https://github.com/ys-ll/uniterm)锛圓pache License 2.0锛夛紝鎰熻阿鍘熶綔鑰呭強鎵€鏈夎础鐚€?- 涓婃父璁稿彲璇佽 [LICENSE](LICENSE)锛岀涓夋柟澹版槑瑙?[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)锛屾敼鍚嶄笌淇敼璇存槑瑙?[NOTICE](NOTICE)

## License

Apache 2.0锛堢户鎵胯嚜涓婃父锛?
> AI鐢熸垚
