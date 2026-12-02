# arii player guide

- [Install arii](#install-arii)
- [Uninstall arii](#uninstall-arii)
- [Make a roll](#make-a-roll)
- [Roll rules](#roll-rules)
- [Presets](#presets)
- [Play with other players](#play-with-other-players)
- [Play with a DM](#play-with-a-dm)
- [Combat](#combat)
- [Privacy and security](#privacy-and-security)

## Install arii

Get the Windows, macOS, and Linux files from the [latest release](https://github.com/evans915/arii/releases/latest). Releases do not include the Android or iOS apps. To use one of those apps, [build it from source](../development/README.md).

### Windows 10 and 11

| Computer | File |
|---|---|
| Intel or AMD | `arii-amd64-installer.exe` |
| ARM, such as Snapdragon | `arii-arm64-installer.exe` |

1. Run the installer.
2. Open **arii** from the Start menu.

The installer lets Windows open invite links in arii.

Windows can show the message "Windows protected your PC". If you trust the file, click **More info** and click **Run anyway**.

arii uses Microsoft Edge WebView2. The installer installs WebView2 if your computer does not have it.

### macOS 12 or newer

The same file works on Intel and Apple Silicon Macs.

1. Download `arii-<version>-macos-universal.dmg`.
2. Open the file.
3. Move **arii** to **Applications**.
4. Open **arii** from **Applications**.

If macOS blocks arii because Apple cannot check it, do these steps only if you trust the file:

1. Click **Done** or **OK**.
2. Open **System Settings**.
3. Click **Privacy & Security**.
4. Find the message about arii and click **Open Anyway**.
5. Enter your password or use Touch ID.
6. Click **Open**.

You must do these steps only one time for each version that macOS blocks.

### Linux on x64 and ARM64

On Ubuntu 24.04 or newer, or Debian 13 or newer, download the `.deb` file. Run this command in the download folder:

```bash
sudo apt install ./arii_<version>_amd64.deb
```

On ARM64, replace `amd64` with `arm64`. Open **arii** from your application menu. You can also use this file on compatible distributions that are based on Ubuntu or Debian.

On other distributions, install GTK 4 and WebKitGTK 6.0:

| Distribution | Packages |
|---|---|
| Fedora | `gtk4` and `webkitgtk6.0` |
| Arch | `gtk4` and `webkitgtk-6.0` |

Download the `.tar.gz` file and run these commands:

```bash
tar xzf arii-<version>-linux-amd64.tar.gz
cd arii-<version>-linux-amd64
./arii
```

On ARM64, replace `amd64` with `arm64`.

To add arii to your application menu, copy these files:

| File | Destination |
|---|---|
| `arii.desktop` | `~/.local/share/applications/` |
| `arii.png` | `~/.local/share/icons/hicolor/512x512/apps/` |
| `arii` | A folder in your `PATH` |

### Android 7.0 or newer

[Build the Android app](../development/README.md#android). Copy `arii-debug.apk` to your phone and open it. Let your browser or file manager install unknown apps if Android asks.

You can play with people who use arii on other systems. If you host on a phone, keep arii open and the screen on. Players can lose their connection when the phone sleeps.

### iOS 15 or newer

[Build the iOS app](../development/README.md#ios). You need a Mac.

### Uninstall arii

| System | Steps |
|---|---|
| Windows | Open **Settings**, click **Apps**, and click **Installed apps**. Find **arii** and click **Uninstall**. |
| macOS | Move **arii** from **Applications** to the Trash. |
| Ubuntu or Debian | Run `sudo apt remove arii`. |
| Other Linux | Delete the files that you copied. |
| Android and iOS | Uninstall the app as usual. This also deletes its data. |

On Windows, the uninstaller removes your presets and name. It also stops Windows from opening invite links in arii. If you used an `.exe` file without the installer, delete it.

On computers, arii keeps relay settings and the information it needs to rejoin a session in other folders. To delete them, delete these folders:

| System | Folders |
|---|---|
| Windows | `%APPDATA%\arii` and `%LOCALAPPDATA%\arii` |
| macOS | `~/Library/Application Support/arii` and `~/Library/Caches/arii` |
| Linux | `~/.config/arii` and `~/.cache/arii` |

On macOS and Linux, your presets and name can stay in the system's web storage.

## Make a roll

Click the dice to add them to **Pool**. You can also type a roll:

| Type | Result |
|---|---|
| `1d20adv + 1d4 + 5` | Advantage, with a d4 and a bonus of 5 |
| `2d20kh1 - 1d4` | The higher d20, minus a d4 |
| `4d6dl1` | 4d6 without the lowest die |

You can keep the highest or lowest dice in a group, or subtract the group. On a computer, press **Space** to roll.

## Roll rules

### Before you roll

To change how a group of dice works, click the group in **Pool**. You can also type these rules:

| Rule | Type | Example use |
|---|---|---|
| Advantage or disadvantage | `1d20adv` or `1d20dis` | D20 tests |
| Count low rolls as a higher number | `2d6mi3` | Great Weapon Fighting |
| Count a d20 roll of 9 or lower as 10 | `1d20mi10` | Reliable Talent |
| Use the highest number on each die | `2d8mi8` | Supreme Healing |
| Roll a group twice and use the higher total | `2d6twice` | Savage Attacker |
| Set a minimum total | `1d20 + 5 min 18` | Indomitable Might |

You can also click **Min total** to set a minimum total. arii uses a minimum of 0 for preset damage.

### After you roll

Click **Reroll or add**. You can change your newest roll. If you are the DM, you can change the newest roll for each NPC name and the newest blind roll for each player.

| Example rule | What to do |
|---|---|
| Heroic Inspiration, Luck, or Seeking Spell | Select a die and click **Reroll die**. |
| Empowered Spell | Select the damage dice and click **Reroll dice**. The button shows the number of dice. |
| Indomitable | Reroll the d20. Then add your Fighter level. |
| Bardic Inspiration or Tactical Mind | Enter a die, such as `1d8`, and click **Add**. |
| Cutting Words | The Bard rolls the die. The other player or the DM enters the result as a negative number, such as `-4`, and clicks **Add**. |
| Boon of Fate | If you roll the dice for your own D20 test, add `2d4` or `-2d4`. If another player rolls them, add or subtract their result. |
| Sorcerous Burst | Add `1d8` for each 8, up to your limit. |
| Stroke of Luck | Select the d20 and click **Change to**. The number replaces the full roll, including advantage or disadvantage. |

For advantage or disadvantage, you can reroll only one of the two d20s at a time. If a rule requires a new roll with advantage, such as Countercharm, make a new roll.

arii shows the earlier results and marks the roll as changed. In a session, people who can see the roll also see the changes. The host's app rejects a change that hides an earlier result. If you change your initiative roll, arii also updates the combat order. It does not replace an initiative value that the DM changed. After a DM changes a monster's initiative roll, they must also change its value in the combat list.

arii does not know your character's features or how many uses you have. You decide when a rule applies.

## Presets

Click **Save current roll** to make a preset. Click **✎** to edit or delete it. If you add damage, you can also select the d20 numbers that cause a critical hit.

If you save damage with an attack, you can roll normal or critical damage after the attack. For critical damage, arii rolls twice the number of damage dice that you add. It does not double the modifier or dice that you subtract.

## Play with other players

One player is the host. The host must keep arii open during the session.

To play online, you need a relay. arii does not include one. One person in your group must set up a relay on Cloudflare. The Cloudflare free plan is sufficient for normal use. Refer to the [relay instructions](../../relay/README.md).

All players in a session need compatible versions of arii. To see your version, click the version number. On a computer, it is at the bottom right. On a phone, it is at the top of the dice tray.

### Host an online session

1. Click **Session**.
2. Click **Set up a relay** or **Relay settings**.
3. Enter the relay address and access key.
4. Click **Save**. arii tests the relay and saves the settings.
5. Click **Host a session**.
6. Click **Copy invite link**.
7. Send the link to your group.

arii keeps the relay settings for your next session. If you do not see **Copy invite link**, update your relay.

### Join with an invite link

1. Install arii.
2. Open the invite link.
3. Click **Open arii**.
4. Make sure that you trust the person who sent the link.
5. Enter your name.
6. Click **Join**.

If arii does not open, copy the link. In arii, click **Session** and paste the link into the join code field. Click **Join**.

You do not need relay settings or an access key when you use an invite link. New players can use the link for a maximum of 7 days. The link stops working sooner if the host makes a new code or ends the session.

### Join with a code

1. Ask the host for the join code.
2. For an online session, enter the host's relay address and access key in **Relay settings**.
3. Click **Session**.
4. Paste the code.
5. Click **Join**.

### Play on a local network

You do not need a relay or an internet connection for a local network session.

If you have not set up a relay, click **Host a session**. If you have set up a relay, click **Host on this network only**. Give the join code to the other players.

On Windows, allow arii through the firewall on private networks if Windows asks.

Players on other networks can use the same VPN as the host, such as [Tailscale](https://tailscale.com). The host must select the VPN address in **Code points at** before they share the code. If you do not use a VPN, use a relay.

### If you lose your connection

arii tries to reconnect for 10 minutes. You keep your place in the session. If you are the DM, you keep that role.

You can continue to roll and change rolls while arii reconnects. After it reconnects, arii sends the rolls and changes that you share. The host must have a version of arii that supports this feature.

arii also tries to rejoin the session if you close it and open it again within 12 hours. The host must keep the session open. If arii cannot rejoin, click **Try again** or **Leave game**.

On a computer, each open copy of arii has a number, starting at 0. A new copy uses the lowest number that is not in use. It tries to rejoin the last session saved for that number.

When you rejoin, arii gets recent shared rolls from the host. You cannot change rolls that you made before you closed arii. If you close arii, you lose private rolls, blind roll results, and rolls that arii has not sent. If you host a session and close arii, the session ends.

### Remove a player

1. Click **Session**.
2. Find the player and click **Remove**.
3. Click the button again to confirm.
4. Click **Make a new code**.
5. Click the button again to confirm.

The new code prevents the removed player from joining again with the old code or link. Other players in the session stay connected.

## Play with a DM

A session can have one DM. The DM and the host can be different players. All players need a current version of arii to use every DM feature.

To select the DM, the host clicks **Session** and clicks **Make DM** next to a player. Hosts can also select themselves. The host can change or remove the DM at any time. The DM can also stop being the DM.

### DM rolls

The DM can select one of these options:

- **Private** shows the roll only to the DM. This is the first option that arii selects for a new DM.
- **Everyone** shows the roll to all players.

A private roll stays on the DM's device unless the DM clicks **Reveal to everyone**. arii marks the roll as revealed.

The DM can also enter an NPC name for a roll. To ask players for a roll, the DM prepares the dice and clicks **Ask for a roll**. Players can add a bonus, such as `5 + 1d4`. For a d20, they can use Reliable Talent. They can also use advantage or disadvantage if the DM did not already include it.

### Player rolls

When a session has a DM, players can select one of these options:

- **Everyone** shows the roll to all players.
- **DM only** shows the roll to you and the DM.
- **Blind** shows the roll only to the DM. The DM's device makes this roll.

## Combat

The DM and the host need a version of arii that supports combat. Each player also needs one to roll initiative. The DM can add other characters manually.

1. The DM clicks **Start combat**.
2. Each player enters an initiative bonus. The bonus can include dice, such as `3 + 1d4`.
3. Each player clicks **Roll initiative**.
4. The DM adds monsters and NPCs if necessary.
5. The DM clicks **Start round 1**.

Players can use advantage or disadvantage on their initiative rolls. arii saves their bonus for the next combat.

arii puts the results in order. If there is a tie, the higher bonus goes first. The DM can change the order or an initiative value.

Every character must have an initiative value before round 1 can start. If a player cannot roll, the DM can enter a value or remove the player from combat. If a player joins late, arii asks them to roll. The player gets turns after they roll.

Players can end their own turns. The DM can go to the next turn or the previous turn.

The DM can add one or more monsters at any time. The DM's device can roll their initiative, or the DM can enter a value. In the combat list, only the DM can see initiative values for monsters and NPCs.

arii does not send hidden characters to players until the DM shows them. During a hidden character's turn, players see "Waiting for the DM…".

## Privacy and security

arii does not have accounts, telemetry, or analytics. It does not save your roll history to disk. It saves your presets, name, initiative bonus, and relay settings on your device.

arii also saves the information that it needs to rejoin a session. On a computer, it saves this information separately for each number. This includes your name, the join code or invite link, a random player ID, and who sees your rolls. arii deletes this information when you leave, when the host removes you, or when arii learns that the session has ended. If arii cannot connect, it keeps the information so that you can try again. If more than 12 hours have passed, arii does not use it. arii deletes it the next time you open the app. On a computer, arii deletes it the next time a copy uses that number. Android backups do not include this information. iPhone and computer backups can include it.

While arii is open, it gets a new value from drand every 5 seconds. On a phone, this stops when arii is in the background. arii does not send information about your rolls to drand. As with other web services, drand can see your IP address.

### Random values

arii always uses the secure random number generator on your device. It does not check the drand signature. An incorrect drand value cannot predict or bias a roll, because arii also uses random bytes from your device.

### Sessions

arii uses AES-256-GCM to encrypt session messages between each player and the host. The host sends shared rolls to the other players. A relay can see IP addresses, the size of messages, and when they are sent. The relay does not need the encryption key and cannot read names or rolls in session messages.

Give join codes and invite links only to your group. Anyone with an invite link can join while the link works. Anyone with a join code can also join if they can connect to the session.

Invite links use a temporary pass and do not contain the relay access key. Use a long, random access key. Someone could use an invite link to guess a short key.

The relay's join page can read the join code in an invite link. If someone changes that page, they could collect the code and use it to read session messages. Use the page only if you trust the person who operates the relay. To avoid the page, paste the link into arii.

### Trust between players

The host's app checks that each shared roll is valid. It also checks that changed rolls show the earlier results. It cannot prove that a roll was random. A changed app could send a false roll.

**DM only** results and hidden characters go through the host's app. A changed host app could read them. arii does not send a DM's private rolls unless the DM reveals them.
