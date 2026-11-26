@core @theme @favicon
Feature: Site icon: a built-in icon answers at /favicon.ico, and the owner can choose a photo for it

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: The built-in icon answers, so a browser does not get a 404
    Then GET "/favicon.ico" returns 200 containing "<svg"
    And GET "/admin" returns 200 containing "/favicon.ico?v="

  Scenario: The owner chooses a photo as the site icon
    Given I upload a 800x600 photo named "brand.jpg"
    When the owner sets the site icon to the photo "brand.jpg"
    And I visit "/favicon.ico"
    Then the response status is 200
    And the response has header "Content-Type" containing "image/jpeg"

  Scenario: The owner removes the photo and the built-in icon comes back
    Given I upload a 800x600 photo named "brand.jpg"
    And the owner sets the site icon to the photo "brand.jpg"
    When the owner removes the site icon
    And I visit "/favicon.ico"
    Then the response has header "Content-Type" containing "image/svg+xml"

  Scenario: The Vani logo is served and the admin and login pages show it
    Then GET "/assets/logo.svg" returns 200 containing "<svg"
    And GET "/admin" returns 200 containing "/assets/logo.svg"
    And a visitor sees "/login" with status 200 containing "/assets/logo.svg"
