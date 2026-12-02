data "caputchin_seat_occupants" "all" {}

# Every troop token holding a seat, with the troops it is attached to.
output "token_troops" {
  value = {
    for p in data.caputchin_seat_occupants.all.pats :
    p.name => [for m in p.memberships : m.troop_name]
  }
}

# Members who can manage at least one troop.
output "troop_managers" {
  value = [
    for u in data.caputchin_seat_occupants.all.users :
    u.email if anytrue([for m in u.memberships : m.perms.manage])
  ]
}
