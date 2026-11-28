// Copyright (C) 2026 NuriNet contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package app

import "strings"

// emojiChoices lists the reaction catalog. An empty query returns all of it.
// A query keeps rows whose name or character contains it. XMPP has no custom
// emoji packs, so the list is Unicode only.
func emojiChoices(query string) (labels, keys []string) {
	query = strings.TrimSpace(query)
	q := strings.ToLower(query)
	for _, emoji := range unicodeEmoji {
		if query != "" && !strings.Contains(strings.ToLower(emoji.Name), q) && !strings.Contains(emoji.Char, query) {
			continue
		}
		labels = append(labels, emoji.Char+"  "+emoji.Name)
		keys = append(keys, emoji.Char)
	}
	return labels, keys
}

type namedEmoji struct {
	Char string
	Name string
}

// unicodeEmoji is a curated reaction catalog. It is not the whole Unicode set.
var unicodeEmoji = []namedEmoji{
	{"👍", "thumbs up"},
	{"👎", "thumbs down"},
	{"❤️", "heart"},
	{"😂", "joy"},
	{"😅", "sweat smile"},
	{"😊", "smile"},
	{"🙂", "slight smile"},
	{"😉", "wink"},
	{"😍", "heart eyes"},
	{"😘", "kiss"},
	{"😎", "sunglasses"},
	{"🤔", "thinking"},
	{"🫡", "salute"},
	{"😮", "open mouth"},
	{"😢", "cry"},
	{"😭", "sob"},
	{"😡", "rage"},
	{"🤯", "exploding head"},
	{"😴", "sleeping"},
	{"🤗", "hug"},
	{"👏", "clap"},
	{"🙏", "pray"},
	{"👌", "ok hand"},
	{"✌️", "victory"},
	{"🤞", "fingers crossed"},
	{"🤝", "handshake"},
	{"👀", "eyes"},
	{"🔥", "fire"},
	{"✨", "sparkles"},
	{"⭐", "star"},
	{"💯", "hundred"},
	{"🎉", "party"},
	{"🎊", "confetti"},
	{"✅", "check"},
	{"❌", "cross"},
	{"⚠️", "warning"},
	{"❗", "exclamation"},
	{"❓", "question"},
	{"💬", "speech"},
	{"💡", "idea"},
	{"📌", "pin"},
	{"🚀", "rocket"},
	{"🎯", "target"},
	{"🐛", "bug"},
	{"💔", "broken heart"},
	{"💜", "purple heart"},
	{"💙", "blue heart"},
	{"💚", "green heart"},
	{"💛", "yellow heart"},
	{"🖤", "black heart"},
	{"🤍", "white heart"},
	{"😀", "grin"},
	{"😁", "beaming"},
	{"😆", "laugh"},
	{"🤣", "rofl"},
	{"😇", "halo"},
	{"🥰", "smiling hearts"},
	{"😗", "kissing"},
	{"😋", "yum"},
	{"😜", "wink tongue"},
	{"🤪", "zany"},
	{"🤓", "nerd"},
	{"😕", "confused"},
	{"🙁", "frown"},
	{"😬", "grimace"},
	{"🙄", "eye roll"},
	{"😳", "flushed"},
	{"🥺", "pleading"},
	{"😱", "scream"},
	{"😤", "triumph"},
	{"🤢", "nauseated"},
	{"🤮", "vomit"},
	{"🤧", "sneeze"},
	{"🤠", "cowboy"},
	{"🤡", "clown"},
	{"👻", "ghost"},
	{"💀", "skull"},
	{"🤖", "robot"},
	{"👋", "wave"},
	{"🖐️", "hand"},
	{"✋", "raised hand"},
	{"👊", "fist"},
	{"✊", "raised fist"},
	{"💪", "muscle"},
	{"🫶", "heart hands"},
	{"🧠", "brain"},
	{"📝", "memo"},
	{"📅", "calendar"},
	{"⏰", "alarm"},
	{"🔗", "link"},
	{"🔒", "lock"},
	{"🔓", "unlock"},
	{"🔑", "key"},
	{"📦", "package"},
	{"🧪", "test tube"},
	{"🛠️", "tools"},
	{"⚙️", "gear"},
	{"💻", "laptop"},
	{"📱", "phone"},
	{"📧", "email"},
	{"🎵", "music"},
	{"📷", "camera"},
	{"🌈", "rainbow"},
	{"☀️", "sun"},
	{"🌙", "moon"},
	{"⚡", "zap"},
	{"❄️", "snowflake"},
	{"☕", "coffee"},
	{"🍕", "pizza"},
	{"🍺", "beer"},
	{"🎂", "cake"},
	{"🎁", "gift"},
	{"🏆", "trophy"},
	{"🚩", "flag"},
	{"♻️", "recycle"},
	{"➕", "plus"},
	{"➖", "minus"},
}
