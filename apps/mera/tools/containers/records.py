"""A record of Mera's for the shared container tests to add and read."""


class Bills:
    def add(self, request, name):
        request("/api/bills", {"id": name.replace(" ", "-"), "name": name, "charges": [{"month": 1, "amountGrosz": 1200}]})

    def names(self, request):
        return {bill["name"] for bill in request("/api/bills")["bills"]}

    def stored(self, db):
        return {row[0] for row in db.execute("SELECT name FROM plans_bills")}
