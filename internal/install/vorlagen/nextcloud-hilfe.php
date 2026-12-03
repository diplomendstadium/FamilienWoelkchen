<?php
// FamilienWölkchen: feste Hilfsbefehle über Nextclouds öffentliche API (OCP)
// für Fälle ohne occ-Befehl (SPEC.md 10.2, 10.4). Keine Änderung an
// Upstream-Dateien, keine frei wählbaren Befehle. Läuft nur als fw-nextcloud
// über die CLI mit NEXTCLOUD_CONFIG_DIR.
//
//   gruppenadmin UID GID   UID zum Gruppenadmin von GID machen (wiederholbar)
//   gruppenadmins-bereinigen UID GID
//                          alle Gruppenadminrechte außer UID@GID entfernen
//                          (nach einer Wiederherstellung, SPEC.md 17.5)
//   links-bereinigen       regelwidrige Freigaben entfernen: Links ohne
//                          Passwort oder Ablauf, abgelaufen oder mit Ablauf
//                          nach mehr als 14 Tagen; Mail- und föderierte
//                          Freigaben (SPEC.md 10.4, 17.5)
//   pruefen                JSON: Konten der Gruppe admin, Gruppenadmins,
//                          Tokens mit gespeichertem Passwort
declare(strict_types=1);

if (PHP_SAPI !== 'cli') {
	exit(2);
}
$re = '/^[a-z][a-z0-9._-]{0,63}$/';
$cmd = $argv[1] ?? '';
if (!in_array($cmd, ['gruppenadmin', 'gruppenadmins-bereinigen', 'links-bereinigen', 'pruefen'], true)) {
	fwrite(STDERR, "unbekannter Befehl\n");
	exit(2);
}
require_once '/opt/familienwoelkchen-nextcloud/aktuell/lib/base.php';

$users = \OCP\Server::get(\OCP\IUserManager::class);
$groups = \OCP\Server::get(\OCP\IGroupManager::class);
$sub = \OCP\Server::get(\OCP\Group\ISubAdmin::class);

if ($cmd === 'gruppenadmin') {
	$uid = $argv[2] ?? '';
	$gid = $argv[3] ?? '';
	if (!preg_match($re, $uid) || !preg_match($re, $gid) || $gid === 'admin') {
		fwrite(STDERR, "ungültige Angaben\n");
		exit(2);
	}
	$u = $users->get($uid);
	$g = $groups->get($gid);
	if ($u === null || $g === null) {
		fwrite(STDERR, "Konto oder Gruppe fehlt\n");
		exit(1);
	}
	if (!$sub->isSubAdminOfGroup($u, $g)) {
		$sub->createSubAdmin($u, $g);
	}
	exit(0);
}

if ($cmd === 'gruppenadmins-bereinigen') {
	$uid = $argv[2] ?? '';
	$gid = $argv[3] ?? '';
	if (!preg_match($re, $uid) || !preg_match($re, $gid)) {
		fwrite(STDERR, "ungültige Angaben\n");
		exit(2);
	}
	$n = 0;
	foreach ($sub->getAllSubAdmins() as $e) {
		if ($e['user']->getUID() !== $uid || $e['group']->getGID() !== $gid) {
			$sub->deleteSubAdmin($e['user'], $e['group']);
			$n++;
		}
	}
	echo json_encode(['entfernt' => $n]), "\n";
	exit(0);
}

$db = \OCP\Server::get(\OCP\IDBConnection::class);

if ($cmd === 'links-bereinigen') {
	$jetzt = new \DateTime('now', new \DateTimeZone('UTC'));
	// Höchstwert 14 Tage; ein Tag Spielraum für das auf Tagesende gesetzte Ablaufdatum.
	$max = (clone $jetzt)->modify('+15 days');
	$q = $db->getQueryBuilder();
	$q->delete('share')->where($q->expr()->in('share_type',
		$q->createNamedParameter([4, 6, 9, 13], \OCP\DB\QueryBuilder\IQueryBuilder::PARAM_INT_ARRAY)));
	$fremd = $q->executeStatement();
	$q = $db->getQueryBuilder();
	$q->delete('share')
		->where($q->expr()->eq('share_type', $q->createNamedParameter(3, \OCP\DB\QueryBuilder\IQueryBuilder::PARAM_INT)))
		->andWhere($q->expr()->orX(
			$q->expr()->isNull('password'),
			$q->expr()->eq('password', $q->createNamedParameter('')),
			$q->expr()->isNull('expiration'),
			$q->expr()->lt('expiration', $q->createNamedParameter($jetzt, \OCP\DB\QueryBuilder\IQueryBuilder::PARAM_DATE)),
			$q->expr()->gt('expiration', $q->createNamedParameter($max, \OCP\DB\QueryBuilder\IQueryBuilder::PARAM_DATE))
		));
	$links = $q->executeStatement();
	echo json_encode(['links' => $links, 'fremd' => $fremd]), "\n";
	exit(0);
}

// pruefen
$admins = [];
$ag = $groups->get('admin');
if ($ag !== null) {
	foreach ($ag->getUsers() as $u) {
		$admins[] = $u->getUID();
	}
}
$gruppenadmins = [];
foreach ($sub->getAllSubAdmins() as $e) {
	$gruppenadmins[] = $e['user']->getUID() . '@' . $e['group']->getGID();
}
$q = $db->getQueryBuilder();
$q->select($q->func()->count('*', 'n'))->from('authtoken')->where($q->expr()->isNotNull('password'));
$r = $q->executeQuery();
$n = (int)$r->fetchOne();
$r->closeCursor();
echo json_encode(['admins' => $admins, 'gruppenadmins' => $gruppenadmins, 'tokens_mit_passwort' => $n]), "\n";
