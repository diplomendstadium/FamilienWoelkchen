-- FamilienWölkchen: Tageszähler (SPEC.md 10.7).
--
-- Zählt je Tag die von eigenen Konten gesendeten Nachrichten mit Inhalt
-- (Einzel- und Gruppenchat getrennt) und die Zahl der Konten mit Anmeldung.
-- Gespeichert werden nur diese drei Zahlen je Tag; Absender, Empfänger und
-- Inhalte nie. Die Kontennamen des laufenden Tages liegen nur im
-- Arbeitsspeicher (damit ein Konto am Tag nur einmal zählt) und sind nach
-- einem Neustart vergessen.

local store = module:open_store("fw_zaehler", "map");

local tag = os.date("%Y-%m-%d");
local einzel, gruppe = 0, 0;
local aktiv, n_aktiv = {}, 0;

local function addiere(t, schluessel, n)
	if n <= 0 then return; end
	local alt = tonumber(store:get(t, schluessel)) or 0;
	store:set(t, schluessel, alt + n);
end

local function sichern()
	addiere(tag, "einzel", einzel);
	addiere(tag, "gruppe", gruppe);
	einzel, gruppe = 0, 0;
	local alt = tonumber(store:get(tag, "aktiv")) or 0;
	if n_aktiv > alt then
		store:set(tag, "aktiv", n_aktiv);
	end
end

local function tageswechsel()
	local jetzt = os.date("%Y-%m-%d");
	if jetzt ~= tag then
		sichern();
		tag, aktiv, n_aktiv = jetzt, {}, 0;
	end
end

local function zaehle(event)
	local stanza = event.stanza;
	if not (stanza:get_child("body")
		or stanza:get_child("encrypted", "eu.siacs.conversations.axolotl")
		or stanza:get_child("encrypted", "urn:xmpp:omemo:2")) then
		return;
	end
	tageswechsel();
	if stanza.attr.type == "groupchat" then
		gruppe = gruppe + 1;
	else
		einzel = einzel + 1;
	end
	-- Kein Rückgabewert: Die Nachricht läuft unverändert weiter.
end

module:hook("pre-message/bare", zaehle, 1000);
module:hook("pre-message/full", zaehle, 1000);
module:hook("pre-message/host", zaehle, 1000);

module:hook("authentication-success", function(event)
	local name = event.session.username;
	if not name then return; end
	tageswechsel();
	if not aktiv[name] then
		aktiv[name] = true;
		n_aktiv = n_aktiv + 1;
	end
end);

module:add_timer(300, function()
	tageswechsel();
	sichern();
	return 300;
end);

module:hook_global("server-stopping", sichern);

function module.unload()
	sichern();
end
