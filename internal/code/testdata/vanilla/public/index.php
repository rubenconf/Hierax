<?php require_once __DIR__ . '/../src/db.php'; ?>
<h1>Clients</h1>
<?php
$sql = "SELECT id, name FROM clients ORDER BY name";
foreach ($pdo->query($sql) as $c) { echo $c['name']; }
?>
<form action="save.php" method="post"></form>
