# arii

<img width="1295" height="851" alt="arii" src="https://github.com/user-attachments/assets/c0aee3b9-517d-465c-85ec-798016f999c7" />

**Actually, Random Is Impossible.**

arii is a dice roller for D&D that takes randomness far too seriously.

**You own your roll.** When you play online, a website or server often rolls for you. With arii, each player installs the app, and their own device makes their rolls.

Software cannot prove that a roll is truly random. arii makes the best attempt it can. Each roll combines two sources:

- **Your device:** the secure random number generator in your operating system. arii gets new random bytes for each die.
- **[drand](https://drand.love):** a public source of random values. A group of independent organizations runs it.

arii runs on Windows, macOS, Linux, Android, and iOS.

## How a roll works

```text
SHA-256(32 random bytes from your device XOR drand value) → die roll
```

1. arii gets 32 random bytes from your device.
2. It uses XOR to combine them with a recent 32-byte value from drand.
3. It hashes the result with SHA-256.
4. It uses the first 64 bits of the hash and Lemire's method to get a die roll. If a value would cause bias, arii discards it and starts again with new bytes.

The drand value is public, but your device's random bytes are not. Someone who knows or changes the drand value still cannot use it to predict or control your roll. If drand is not available, arii uses only the random bytes from your device. The status at the bottom left shows the current source. On a phone, it is at the top of the dice tray.

In a session, the host's app checks that each shared roll is valid. Read more about this in [Privacy and security](docs/guide/README.md#privacy-and-security).

The code is in [entropy.go](internal/roller/entropy.go) and [roller.go](internal/roller/roller.go).

## Features

- Roll dice with any number of sides, or type a roll such as `1d20adv + 1d4 + 5`.
- Use many roll rules from the 2024 version of fifth edition, including advantage, rerolls, and minimum rolls.
- Reroll dice or add to a roll. arii keeps the earlier results.
- Save presets for attacks, damage, and critical hits.
- Play online or on a local network. Online sessions use a relay that your group sets up.
- Let a DM make private rolls, ask for rolls, and roll as NPCs.
- Track initiative, turns, and rounds in combat.

arii has no accounts, telemetry, or analytics. It encrypts session messages between each player and the host.

## Get started

| System | How to install |
|---|---|
| Windows, macOS, and Linux | Download the [latest release](../../releases/latest). |
| Android and iOS | [Build the app from source](docs/development/README.md). |

Refer to the [installation instructions](docs/guide/README.md#install-arii) for your system.

You do not need a relay to roll alone or play on a local network. To play online, one person in your group must [set up a relay](relay/README.md) on Cloudflare. The other players can join with an invite link.

## More information

- [Player guide](docs/guide/README.md): installation, roll rules, sessions, DM features, combat, and privacy
- [Relay instructions](relay/README.md): relay setup and updates
- [Developer guide](docs/development/README.md): builds, tests, releases, and project files

If private vulnerability reporting is available on GitHub, use it to report security problems. Do not put the details in a public issue.

## Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

SignPath Foundation has not approved arii yet. Until it does, the Windows files are not signed.

- Committers and reviewers: [evans915](https://github.com/evans915)
- Approvers: [evans915](https://github.com/evans915)

GitHub Actions builds each release from the tagged source code. The approver must approve each signing request, and signs only files from that build.

### Privacy

arii does not collect personal information or send it to the developer. arii connects to the public drand service, as described in [How a roll works](#how-a-roll-works). It connects to other systems only when you use them, such as a relay or another player's session. Read [Privacy and security](docs/guide/README.md#privacy-and-security) for the details.

## License

arii uses the [MIT License](LICENSE). The licenses for the software that arii includes are in [licenses.txt](frontend/public/licenses.txt). To see them in arii, click the version number and click **Licenses**.

This work includes material from the System Reference Document 5.2.1 ("SRD 5.2.1") by Wizards of the Coast LLC, available at https://www.dndbeyond.com/srd. The SRD 5.2.1 is licensed under the Creative Commons Attribution 4.0 International License, available at https://creativecommons.org/licenses/by/4.0/legalcode.
