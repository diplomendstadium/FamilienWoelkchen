-- FamilienWölkchen: alte OMEMO-Geräte entfernen (SPEC.md 10.7).
--
-- Hält je Konto und OMEMO-Gerät den Tag der letzten Aktivität fest und
-- entfernt beim täglichen Aufräumen Geräte, die seit fw_geraete_tage Tagen
-- nicht aktiv waren, aus der Geräteliste des Kontos (alte Fassung
-- eu.siacs.conversations.axolotl und OMEMO 2) samt ihrem Schlüsselbündel.
-- Gespeichert werden je Gerät nur der Tag (Tage seit 1970) und ein
-- gekürzter Prüfwert der Ressource, unter der es zuletzt gesehen wurde; nie
-- Inhalte, Kontakte oder Uhrzeiten.
--
-- Aktiv ist ein Gerät, wenn es verschlüsselt sendet, sein Bündel
-- veröffentlicht, sich in die Geräteliste einträgt, wenn seine Ressource
-- sich an- oder abmeldet oder beim Aufräumen verbunden ist. Geräte ohne
-- Eintrag (etwa vor dem Update) zählen ab dem ersten Aufräumen. Eine App,
-- die noch benutzt wird, trägt sich nach dem Entfernen selbst wieder ein
-- (XEP-0384); Kontakte erfahren die neue Liste über die übliche
-- PEP-Benachrichtigung. Beim Löschen eines Kontos löscht Prosody auch
-- diesen Speicher.

local st = require "prosody.util.stanza";
local jid = require "prosody.util.jid";
local hashes = require "prosody.util.hashes";
local cache = require "prosody.util.cache";
local usermanager = require "prosody.core.usermanager";

local mod_pep = module:depends("pep");
local store = module:open_store("fw_geraete");
local tage = module:get_option_integer("fw_geraete_tage", 28, 1);
local sitzungen = prosody.hosts[module.host].sessions;

local arten = {
	{ kurz = "a", ns = "eu.siacs.conversations.axolotl", liste = "eu.siacs.conversations.axolotl.devicelist", tag = "list" },
	{ kurz = "2", ns = "urn:xmpp:omemo:2", liste = "urn:xmpp:omemo:2:devices", tag = "devices" },
};
local alt_buendel = "eu.siacs.conversations.axolotl.bundles:";
local neu_buendel = "urn:xmpp:omemo:2:bundles";

local function heute()
	return math.floor(os.time() / 86400);
end

local function pruefwert(resource)
	if not resource then return nil; end
	return hashes.sha256(resource, true):sub(1, 16);
end

local function geraete_id(s)
	if type(s) == "string" and s:match("^%d+$") and #s <= 10 then
		return s;
	end
end

-- Schon heute geschrieben (Konto, Gerät, Prüfwert): spart Schreibzugriffe
-- bei jeder Nachricht. Nur im Arbeitsspeicher.
local geschrieben = cache.new(5000);

local function merke(user, schluessel, r)
	local t = heute();
	local ck = user .. "\0" .. schluessel;
	if geschrieben:get(ck) == t .. (r or "") then return; end
	local d = store:get(user) or {};
	local e = d[schluessel];
	if not (e and e.t == t and (not r or e.r == r)) then
		d[schluessel] = { t = t, r = r or (e and e.r) };
		store:set(user, d);
	end
	geschrieben:set(ck, t .. (r or ""));
end

-- Verschlüsselte Nachricht eines eigenen Kontos: Absendergerät aktiv.
local function nachricht(event)
	local origin, stanza = event.origin, event.stanza;
	if not (origin and origin.type == "c2s" and origin.username) then return; end
	for _, a in ipairs(arten) do
		local enc = stanza:get_child("encrypted", a.ns);
		local header = enc and enc:get_child("header");
		local sid = header and geraete_id(header.attr.sid);
		if sid then
			merke(origin.username, a.kurz .. ":" .. sid, pruefwert(origin.resource));
		end
	end
	-- Kein Rückgabewert: Die Nachricht läuft unverändert weiter.
end

module:hook("pre-message/bare", nachricht, 1000);
module:hook("pre-message/full", nachricht, 1000);
module:hook("pre-message/host", nachricht, 1000);

-- Neue Geräteliste des Kontos: neue Geräte zählen ab heute; trägt sich
-- genau ein Gerät neu ein, ist es das der veröffentlichenden Ressource.
-- Einträge für Geräte, die nicht mehr in der Liste stehen, entfallen.
local function liste_gesehen(user, a, item, r)
	local liste = item and item:get_child(a.tag, a.ns);
	if not liste then return; end
	local d = store:get(user) or {};
	local t, neu, da, geaendert = heute(), {}, {}, false;
	for g in liste:childtags("device") do
		local gid = geraete_id(g.attr.id);
		if gid then
			local k = a.kurz .. ":" .. gid;
			da[k] = true;
			if not d[k] then
				d[k] = { t = t };
				neu[#neu + 1] = k;
				geaendert = true;
			end
		end
	end
	if #neu == 1 and r then
		d[neu[1]].r = r;
	end
	local praefix = a.kurz .. ":";
	for k in pairs(d) do
		if k:sub(1, #praefix) == praefix and not da[k] then
			d[k] = nil;
			geaendert = true;
		end
	end
	if geaendert then
		store:set(user, next(d) and d or nil);
	end
end

local function veroeffentlicht(event)
	local service, node, actor = event.service, event.node, event.actor;
	local user = service.config.pep_username;
	-- actor true: das Aufräumen selbst.
	if not user or type(actor) ~= "string" then return; end
	local _, _, resource = jid.split(actor);
	local r = pruefwert(resource);
	if node:sub(1, #alt_buendel) == alt_buendel then
		local gid = geraete_id(node:sub(#alt_buendel + 1));
		if gid then merke(user, "a:" .. gid, r); end
	elseif node == neu_buendel then
		local gid = geraete_id(event.id);
		if gid then merke(user, "2:" .. gid, r); end
	else
		for _, a in ipairs(arten) do
			if node == a.liste then
				liste_gesehen(user, a, event.item, r);
			end
		end
	end
end

module:handle_items("pep-service", function(event)
	event.item.service.events.add_handler("item-published", veroeffentlicht);
end, function(event)
	event.item.service.events.remove_handler("item-published", veroeffentlicht);
end, true);

-- Geräte, deren Ressourcen verbunden sind oder sich gerade an- oder
-- abmelden, sind heute aktiv.
local function ressourcen_aktiv(user, d, ressourcen, t)
	local geaendert = false;
	for _, e in pairs(d) do
		if e.r and ressourcen[e.r] and e.t ~= t then
			e.t = t;
			geaendert = true;
		end
	end
	return geaendert;
end

local function sitzung(event)
	local s = event.session;
	if not (s and s.username and s.resource) then return; end
	local d = store:get(s.username);
	if d and ressourcen_aktiv(s.username, d, { [pruefwert(s.resource)] = true }, heute()) then
		store:set(s.username, d);
	end
end

module:hook("resource-bind", sitzung);
module:hook("resource-unbind", sitzung);

-- Räumt ein Konto auf und liefert die Zahl der entfernten Geräte.
local function konto_aufraeumen(user, t)
	local d = store:get(user) or {};
	local online = {};
	local us = sitzungen[user];
	if us and us.sessions then
		for res in pairs(us.sessions) do
			online[pruefwert(res)] = true;
		end
	end
	local geaendert = ressourcen_aktiv(user, d, online, t);
	local service = mod_pep.get_pep_service(user);
	local gelistet, entfernt = {}, 0;
	for _, a in ipairs(arten) do
		local ok, items = service:get_items(a.liste, true, "current");
		local item = ok and items and items.current;
		local liste = item and item:get_child(a.tag, a.ns);
		if liste then
			local alt = {};
			for g in liste:childtags("device") do
				local gid = geraete_id(g.attr.id);
				if gid then
					local k = a.kurz .. ":" .. gid;
					local e = d[k];
					if not e then
						e = { t = t };
						d[k] = e;
						geaendert = true;
					end
					if t - e.t >= tage then
						alt[gid] = true;
					else
						gelistet[k] = true;
					end
				end
			end
			if next(alt) then
				local neu = st.clone(item);
				neu:get_child(a.tag, a.ns):maptags(function(c)
					if c.name == "device" and alt[c.attr.id] then return nil; end
					return c;
				end);
				local okp, err = service:publish(a.liste, true, "current", neu);
				if okp then
					for gid in pairs(alt) do
						if a.kurz == "a" then
							service:delete(alt_buendel .. gid, true);
						else
							service:retract(neu_buendel, true, gid, st.stanza("retract", { id = gid }));
						end
						entfernt = entfernt + 1;
					end
				else
					module:log("warn", "OMEMO-Geräteliste nicht geschrieben: %s", tostring(err));
					for gid in pairs(alt) do gelistet[a.kurz .. ":" .. gid] = true; end
				end
			end
		end
	end
	for k in pairs(d) do
		if not gelistet[k] then
			d[k] = nil;
			geaendert = true;
		end
	end
	if geaendert then
		store:set(user, next(d) and d or nil);
	end
	return entfernt;
end

module:add_item("shell-command", {
	section = "fw";
	section_desc = "FamilienWölkchen";
	name = "geraete_aufraeumen";
	desc = "Entfernt OMEMO-Geräte ohne Aktivität aus den Gerätelisten";
	args = { { name = "host"; type = "string" } };
	host_selector = "host";
	handler = function(self, host) --luacheck: ignore 212/self
		local t = heute();
		local n, fehler = 0, 0;
		for user in usermanager.users(host) do
			local ok, m = pcall(konto_aufraeumen, user, t);
			if ok then
				n = n + m;
			else
				fehler = fehler + 1;
				module:log("warn", "OMEMO-Aufräumen eines Kontos gescheitert: %s", tostring(m));
			end
		end
		return true, ("entfernt %d fehler %d"):format(n, fehler);
	end;
});
