@core @setup @starter
Feature: A new Web Shop starts with an about page, a contact page and a header menu

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin

  Scenario: Choosing the Web Shop creates the about and contact pages and the menu
    When I create the admin "Lan" "owner@example.com" with password "correct horse 42"
    And I choose the site type "webshop"
    And I choose the theme "market"
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published
    Then a visitor sees "/about-us" with status 200 containing "Tell visitors who you are"
    And a visitor sees "/contact" with status 200 containing "Phone, email and address"
    And a visitor sees the menu link "About us" to "/about-us" on "/"
    And a visitor sees the menu link "Contact" to "/contact" on "/"
    And a visitor sees the menu link "Shop" to "/shop" on "/"

  Scenario: Choosing the Web Shop also makes the starter shop categories
    When I create the admin "Lan" "owner@example.com" with password "correct horse 42"
    And I choose the site type "webshop"
    Then within 5 seconds the shop has the category "New arrivals"
    And within 5 seconds the shop has the category "Best sellers"
    And within 5 seconds the shop has the category "On sale"
