-- FamilienWölkchen: stabile Nachrichten-IDs in Gruppenchats (SPEC.md 10.7).
--
-- Reaktionen (XEP-0444) beziehen sich in Gruppen auf die ID, die der Raum
-- einer Nachricht gibt (XEP-0359, stanza-id). Conversations, Dino und andere
-- Apps lassen Reaktionen in Gruppen nur zu, wenn der Raum solche IDs vergibt
-- und das in seinen Merkmalen meldet. Prosody vergibt sie sonst nur mit
-- mod_muc_mam, dem Nachrichtenarchiv, das hier absichtlich fehlt.
--
-- Dieses Modul gehört nur in die Gruppenkomponente. Es gibt jeder Nachricht
-- eine zufällige ID, bevor sie verteilt wird und in den Verlauf im
-- Arbeitsspeicher kommt, und entfernt IDs, die ein Absender im Namen des
-- Raums mitschickt. Es speichert und protokolliert nichts.

local st = require "prosody.util.stanza";
local uuid = require "prosody.util.uuid";
local jid_prep = require "prosody.util.jid".prep;

local xmlns_sid = "urn:xmpp:sid:0";

-- Vor mod_muc selbst (Priorität -1), das den Verlauf aus derselben Nachricht
-- füllt: Wer später beitritt, sieht dieselbe ID.
module:hook("muc-broadcast-message", function(event)
	local room, stanza = event.room, event.stanza;
	stanza:maptags(function(tag)
		if tag.name == "stanza-id" and tag.attr.xmlns == xmlns_sid and jid_prep(tag.attr.by) == room.jid then
			return nil;
		end
		return tag;
	end);
	stanza:add_direct_child(st.stanza("stanza-id", { xmlns = xmlns_sid, by = room.jid, id = uuid.generate() }));
	-- Kein Rückgabewert: Die Nachricht läuft weiter.
end, 1);

module:hook("muc-disco#info", function(event)
	event.reply:tag("feature", { var = xmlns_sid }):up();
end);
