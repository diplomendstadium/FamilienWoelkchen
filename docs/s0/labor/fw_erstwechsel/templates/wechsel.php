<?php /* Labor-Prototyp (S0) */ ?>
<div class="guest-box">
	<h2>Neues Passwort festlegen</h2>
	<?php if ($_['fehler'] !== '') { ?><p class="warning"><?php p($_['fehler']); ?></p><?php } ?>
	<form method="post">
		<input type="hidden" name="requesttoken" value="<?php p($_['requesttoken']); ?>">
		<p><label>Bisheriges Passwort <input type="password" name="alt" autocomplete="current-password" required></label></p>
		<p><label>Neues Passwort <input type="password" name="neu" autocomplete="new-password" required></label></p>
		<p><button type="submit">Speichern</button></p>
	</form>
</div>
