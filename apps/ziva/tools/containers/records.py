"""A record of ziva's for the shared container tests to add and read."""


class Recipes:
    def add(self, request, name):
        request("/api/recipes", {"name": name, "servings": 2})

    def names(self, request):
        return {recipe["name"] for recipe in request("/api/recipes")}

    def stored(self, db):
        return {row[0] for row in db.execute("SELECT name FROM mealprep_recipes")}
