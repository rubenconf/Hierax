package Shop::Tax;

sub rate {
    my ($x, $y) = @_;
    return round_up($y);
}

sub round_up { return $_[0]; }

sub exempt { return $_[1]; }

1;
